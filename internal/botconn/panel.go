package botconn

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// PanelSettings are the owner's in-bot preferences, persisted 0600 and
// applied for real: notifications off suppresses /bot/notify (unless
// urgent), the approval timeout is the default card lifetime, and the
// language switches the bot's own menu texts (fa default, en optional).
type PanelSettings struct {
	Notifications      bool   `json:"notifications"`
	ApprovalTimeoutSec int    `json:"approval_timeout_seconds"`
	Language           string `json:"language"` // "fa" or "en"
}

func defaultPanelSettings() PanelSettings {
	return PanelSettings{Notifications: true, ApprovalTimeoutSec: 300, Language: "fa"}
}

// Task is one agent task the owner can watch and control in the bot.
type Task struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Status    string    `json:"status"` // pending|running|paused|cancelled|done|failed
	Detail    string    `json:"detail,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// BotEvent is one thing the owner did in the bot, queued for the
// agent: a chat message, media, a menu/task/notify button click, an
// approval decision, or pairing. IDs increase monotonically so the
// agent long-polls with ?after=<id>.
type BotEvent struct {
	ID           int64     `json:"id"`
	Type         string    `json:"type"` // message|media|callback|task_action|approval|paired|command
	Time         time.Time `json:"time"`
	ChatID       int64     `json:"chat_id"`
	FromID       int64     `json:"from_id"`
	MessageID    int       `json:"message_id,omitempty"`
	Text         string    `json:"text,omitempty"`
	Caption      string    `json:"caption,omitempty"`
	MediaKind    string    `json:"media_kind,omitempty"`
	MediaPath    string    `json:"media_path,omitempty"`
	CallbackData string    `json:"callback_data,omitempty"`
	TaskID       string    `json:"task_id,omitempty"`
	Action       string    `json:"action,omitempty"`
}

type panelState struct {
	Settings       PanelSettings `json:"settings"`
	Tasks          []Task        `json:"tasks,omitempty"`
	Events         []BotEvent    `json:"events,omitempty"`
	NextEventID    int64         `json:"next_event_id"`
	TasksMessageID int           `json:"tasks_message_id,omitempty"`
}

// PanelStore persists panel settings, tasks and the owner-event inbox
// in one JSON file (0600), surviving daemon restarts.
type PanelStore struct {
	mu      sync.Mutex
	path    string
	state   panelState
	changed chan struct{}
}

func NewPanelStore(path string) (*PanelStore, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	s := &PanelStore{path: path, changed: make(chan struct{})}
	s.state.Settings = defaultPanelSettings()
	s.state.NextEventID = 1
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, fmt.Errorf("read bot panel state: %w", err)
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &s.state); err != nil {
			return nil, fmt.Errorf("parse bot panel state: %w", err)
		}
		if s.state.Settings.Language == "" {
			s.state.Settings = defaultPanelSettings()
		}
		if s.state.NextEventID <= 0 {
			s.state.NextEventID = 1
		}
	}
	return s, nil
}

func (s *PanelStore) saveLocked() error {
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	return os.Chmod(s.path, 0o600)
}

func (s *PanelStore) broadcastLocked() {
	close(s.changed)
	s.changed = make(chan struct{})
}

// Settings returns the panel preferences.
func (s *PanelStore) Settings() PanelSettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Settings
}

// UpdateSettings applies and persists new preferences.
func (s *PanelStore) UpdateSettings(next PanelSettings) (PanelSettings, error) {
	if next.Language != "fa" && next.Language != "en" {
		next.Language = "fa"
	}
	if next.ApprovalTimeoutSec <= 0 {
		next.ApprovalTimeoutSec = 300
	}
	if next.ApprovalTimeoutSec > 3600 {
		next.ApprovalTimeoutSec = 3600
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Settings = next
	if err := s.saveLocked(); err != nil {
		return PanelSettings{}, err
	}
	return next, nil
}

// AppendEvent queues one owner event for the agent and wakes waiters.
func (s *PanelStore) AppendEvent(ev BotEvent) BotEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	ev.ID = s.state.NextEventID
	s.state.NextEventID++
	if ev.Time.IsZero() {
		ev.Time = time.Now().UTC()
	}
	s.state.Events = append(s.state.Events, ev)
	if len(s.state.Events) > 500 {
		s.state.Events = s.state.Events[len(s.state.Events)-500:]
	}
	_ = s.saveLocked()
	s.broadcastLocked()
	return ev
}

// EventsAfter returns queued events with ID > after.
func (s *PanelStore) EventsAfter(after int64) []BotEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []BotEvent
	for _, ev := range s.state.Events {
		if ev.ID > after {
			out = append(out, ev)
		}
	}
	return out
}

// WaitEvents long-polls until an event after the cursor exists or the
// timeout runs out (empty slice then).
func (s *PanelStore) WaitEvents(ctx context.Context, after int64, timeout time.Duration) []BotEvent {
	deadline := time.Now().Add(timeout)
	for {
		if evs := s.EventsAfter(after); len(evs) > 0 {
			return evs
		}
		remain := time.Until(deadline)
		if remain <= 0 {
			return nil
		}
		s.mu.Lock()
		changed := s.changed
		s.mu.Unlock()
		timer := time.NewTimer(remain)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-changed:
			timer.Stop()
		case <-timer.C:
			return s.EventsAfter(after)
		}
	}
}

// CreateTask registers an agent task for the owner's panel.
func (s *PanelStore) CreateTask(title, status, detail string) (Task, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Task{}, fmt.Errorf("task title is required")
	}
	if status == "" {
		status = "running"
	}
	if !validTaskStatus(status) {
		return Task{}, fmt.Errorf("invalid task status %q", status)
	}
	raw := make([]byte, 6)
	if _, err := rand.Read(raw); err != nil {
		return Task{}, err
	}
	now := time.Now().UTC()
	task := Task{ID: hex.EncodeToString(raw), Title: title, Status: status, Detail: detail, CreatedAt: now, UpdatedAt: now}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Tasks = append(s.state.Tasks, task)
	if len(s.state.Tasks) > 100 {
		s.state.Tasks = s.state.Tasks[len(s.state.Tasks)-100:]
	}
	if err := s.saveLocked(); err != nil {
		return Task{}, err
	}
	return task, nil
}

func validTaskStatus(status string) bool {
	switch status {
	case "pending", "running", "paused", "cancelled", "done", "failed":
		return true
	}
	return false
}

// Tasks returns all registered tasks, newest last.
func (s *PanelStore) Tasks() []Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Task, len(s.state.Tasks))
	copy(out, s.state.Tasks)
	return out
}

// UpdateTask changes one task's status/detail.
func (s *PanelStore) UpdateTask(id, status, detail string) (Task, error) {
	if status != "" && !validTaskStatus(status) {
		return Task{}, fmt.Errorf("invalid task status %q", status)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Tasks {
		if s.state.Tasks[i].ID == id {
			if status != "" {
				s.state.Tasks[i].Status = status
			}
			if detail != "" {
				s.state.Tasks[i].Detail = detail
			}
			s.state.Tasks[i].UpdatedAt = time.Now().UTC()
			if err := s.saveLocked(); err != nil {
				return Task{}, err
			}
			return s.state.Tasks[i], nil
		}
	}
	return Task{}, fmt.Errorf("task not found")
}

// TasksMessageID is the bot message showing the task list, edited in
// place when a status changes.
func (s *PanelStore) TasksMessageID() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.TasksMessageID
}

func (s *PanelStore) SetTasksMessageID(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.TasksMessageID = id
	_ = s.saveLocked()
}
