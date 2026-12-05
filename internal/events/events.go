// Package events is the sink for real-time Telegram updates.
//
// Every new message the daemon receives is appended as one JSON line to
// events.jsonl and kept in a small in-memory ring buffer that the local
// API serves. Nothing is sent anywhere else.
package events

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/gotd/td/tg"
)

// Event is one real-time update worth recording.
type Event struct {
	Type      string    `json:"type"` // "new_message"
	Time      time.Time `json:"time"`
	ChatID    int64     `json:"chat_id"`
	ChatTitle string    `json:"chat_title,omitempty"`
	FromID    int64     `json:"from_id,omitempty"`
	FromName  string    `json:"from_name,omitempty"`
	MessageID int       `json:"message_id"`
	Text      string    `json:"text,omitempty"`
	Out       bool      `json:"out"`
	// AutoRead is true when the daemon marked this message as read on
	// arrival (auto-read enabled and the read succeeded).
	AutoRead bool `json:"auto_read,omitempty"`
}

// Sink appends events to a JSONL file and keeps the most recent ones
// in memory.
type Sink struct {
	mu      sync.Mutex
	path    string
	file    *os.File
	ring    []Event
	maxRing int
}

// New opens (or creates) the JSONL file at path. The file is created
// with 0600 permissions.
func New(path string, maxRing int) (*Sink, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open events file: %w", err)
	}
	if maxRing <= 0 {
		maxRing = 500
	}
	return &Sink{path: path, file: f, maxRing: maxRing}, nil
}

// Append records one event.
func (s *Sink) Append(ev Event) error {
	data, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.file.Write(append(data, '\n')); err != nil {
		return err
	}
	s.ring = append(s.ring, ev)
	if len(s.ring) > s.maxRing {
		s.ring = s.ring[len(s.ring)-s.maxRing:]
	}
	return nil
}

// Recent returns up to n of the most recent events, oldest first.
func (s *Sink) Recent(n int) []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n <= 0 || n > len(s.ring) {
		n = len(s.ring)
	}
	out := make([]Event, n)
	copy(out, s.ring[len(s.ring)-n:])
	return out
}

// Close flushes and closes the events file.
func (s *Sink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.file.Close()
}

// NewMessageEvent converts a gotd new-message update into an Event.
// It returns false when the update is not a plain text message.
func NewMessageEvent(u *tg.UpdateNewMessage, e tg.Entities) (Event, bool) {
	msg, ok := u.Message.(*tg.Message)
	if !ok || msg.Message == "" {
		return Event{}, false
	}
	ev := Event{
		Type:      "new_message",
		Time:      time.Unix(int64(msg.Date), 0).UTC(),
		MessageID: msg.ID,
		Text:      msg.Message,
		Out:       msg.Out,
		ChatID:    peerID(msg.PeerID),
		FromID:    peerID(msg.FromID),
	}
	if u := e.Users[ev.FromID]; u != nil {
		ev.FromName = displayName(u.FirstName, u.LastName, u.Username)
	}
	switch peer := msg.PeerID.(type) {
	case *tg.PeerChannel:
		if ch := e.Channels[peer.ChannelID]; ch != nil {
			ev.ChatTitle = ch.Title
		}
	case *tg.PeerChat:
		if ch := e.Chats[peer.ChatID]; ch != nil {
			ev.ChatTitle = ch.Title
		}
	case *tg.PeerUser:
		if u := e.Users[peer.UserID]; u != nil {
			ev.ChatTitle = displayName(u.FirstName, u.LastName, u.Username)
		}
	}
	return ev, true
}

// NewChannelMessageEvent converts a new channel message update.
func NewChannelMessageEvent(u *tg.UpdateNewChannelMessage, e tg.Entities) (Event, bool) {
	return NewMessageEvent(&tg.UpdateNewMessage{
		Message:  u.Message,
		Pts:      u.Pts,
		PtsCount: u.PtsCount,
	}, e)
}

func peerID(p tg.PeerClass) int64 {
	switch v := p.(type) {
	case *tg.PeerUser:
		return v.UserID
	case *tg.PeerChat:
		return v.ChatID
	case *tg.PeerChannel:
		return v.ChannelID
	default:
		return 0
	}
}

func displayName(first, last, username string) string {
	name := first
	if last != "" {
		if name != "" {
			name += " "
		}
		name += last
	}
	if name == "" {
		name = username
	}
	return name
}
