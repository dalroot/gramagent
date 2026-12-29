// Package approvals is the standard approval-request flow for agents.
//
// An agent that is about to do something sensitive asks the user in
// Telegram first: the daemon sends an approval-request message to the
// user's chat, the user replies «تأیید»/«رد» (or approve/deny) to that
// exact message, and the agent long-polls the local API for the
// decision. Only a reply from the user the request was sent to counts.
//
// Requests are stored in a JSON file (0600) in the data directory, so
// a pending request survives a daemon restart.
//
// This is AgentGram's own approval flow. It does not replace another
// app's built-in approval card (for example Muse's system card): such
// a card can only be decided inside that app, unless that app itself
// connects to this API and treats the Telegram decision as its own.
package approvals

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Status is the state of an approval request.
type Status string

const (
	StatusPending  Status = "pending"
	StatusApproved Status = "approved"
	StatusDenied   Status = "denied"
	StatusExpired  Status = "expired"
)

// DefaultTimeout is how long a request stays pending when the caller
// does not set a timeout.
const DefaultTimeout = 5 * time.Minute

// MaxTimeout caps a request's lifetime.
const MaxTimeout = time.Hour

// Request is one approval request.
type Request struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Details    string `json:"details,omitempty"`
	Chat       string `json:"chat"`
	ChatID     int64  `json:"chat_id"`
	ApproverID int64  `json:"approver_id"`
	Status     Status `json:"status"`
	// Channel is how the card was delivered: "account" (reply card
	// from the AgentGram account, before a bot exists) or "bot"
	// (glass-button card in the connected bot).
	Channel string `json:"channel,omitempty"`
	// Destination is the exact target of the work being approved
	// (for example a site host), shown on the card.
	Destination string `json:"destination,omitempty"`
	MessageID   int    `json:"message_id,omitempty"`
	// Text is the exact request message sent to Telegram, kept so the
	// daemon can edit it in place once the user decides.
	Text      string     `json:"text,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	DecidedAt *time.Time `json:"decided_at,omitempty"`
	DecidedBy int64      `json:"decided_by,omitempty"`
}

// MessageText renders the approval-request message sent to the user.
// A user account cannot send inline buttons, so the decision is a
// reply to this message.
func MessageText(title, details string) string {
	var b strings.Builder
	b.WriteString("🔐 درخواست تأیید\n")
	b.WriteString(title)
	if strings.TrimSpace(details) != "" {
		b.WriteString("\n\n")
		b.WriteString(details)
	}
	b.WriteString("\n\nچون هنوز رباتی ساخته نشده، این کارت دکمهٔ شیشه‌ای ندارد؛ به محض ساخته شدن ربات، کارت‌های بعدی با دکمهٔ شیشه‌ای در خود ربات می‌آیند.")
	b.WriteString("\n\nبرای تأیید روی همین پیام ریپلای کن: تأیید\nبرای رد روی همین پیام ریپلای کن: رد")
	b.WriteString("\nReply to this message: approve / deny")
	return b.String()
}

// BotMessageText renders the glass-button card sent by the connected
// bot. The buttons carry the decision, so no reply instruction is
// needed; the exact destination is shown when known.
func BotMessageText(title, details, destination string) string {
	var b strings.Builder
	b.WriteString("🔐 درخواست تأیید\n")
	b.WriteString(title)
	if strings.TrimSpace(destination) != "" {
		b.WriteString("\n\nمقصد دقیق: ")
		b.WriteString(strings.TrimSpace(destination))
	}
	if strings.TrimSpace(details) != "" {
		b.WriteString("\n\n")
		b.WriteString(details)
	}
	b.WriteString("\n\nشروع کنم؟")
	return b.String()
}

// DecidedText renders the request message after a decision or expiry,
// for editing the original message in place.
func (r Request) DecidedText() string {
	base := r.Text
	if base == "" {
		base = MessageText(r.Title, r.Details)
	}
	switch r.Status {
	case StatusApproved:
		return base + "\n\n✅ تأیید شد"
	case StatusDenied:
		return base + "\n\n❌ رد شد"
	case StatusExpired:
		return base + "\n\n⏰ منقضی شد"
	default:
		return base
	}
}

// ParseDecision reports whether a reply text is an approval or a
// denial. Only an exact decision word counts, so ordinary chat that
// merely mentions approval never decides a request.
func ParseDecision(text string) (approved, ok bool) {
	t := strings.TrimSpace(strings.ToLower(text))
	t = strings.Trim(t, " .!،,؛;:")
	switch t {
	case "تأیید", "تایید", "approve", "approved", "👍":
		return true, true
	case "رد", "deny", "denied", "👎":
		return false, true
	default:
		return false, false
	}
}

// ErrNotFound is returned for an unknown request ID.
var ErrNotFound = errors.New("approval request not found")

// Store keeps approval requests in memory and in a JSON file (0600).
type Store struct {
	mu       sync.Mutex
	path     string
	requests map[string]*Request
	order    []string
	changed  chan struct{} // closed and replaced on every mutation
	now      func() time.Time
}

// NewStore opens (or creates) the store at path and reloads any
// requests from a previous run. Expired pending requests are marked
// expired on load.
func NewStore(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	s := &Store{
		path:     path,
		requests: map[string]*Request{},
		changed:  make(chan struct{}),
		now:      time.Now,
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, fmt.Errorf("read approvals file: %w", err)
	}
	if len(data) == 0 {
		return s, nil
	}
	var saved []*Request
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, fmt.Errorf("parse approvals file: %w", err)
	}
	now := s.now()
	dirty := false
	for _, r := range saved {
		if r == nil || r.ID == "" {
			continue
		}
		if r.Status == StatusPending && !r.ExpiresAt.IsZero() && now.After(r.ExpiresAt) {
			r.Status = StatusExpired
			dirty = true
		}
		if _, dup := s.requests[r.ID]; !dup {
			s.order = append(s.order, r.ID)
		}
		s.requests[r.ID] = r
	}
	if dirty {
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// saveLocked writes the whole store atomically with 0600 permissions.
// The caller must hold s.mu (NewStore calls it before publishing s).
func (s *Store) saveLocked() error {
	out := make([]*Request, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, s.requests[id])
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write approvals file: %w", err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("replace approvals file: %w", err)
	}
	return os.Chmod(s.path, 0o600)
}

// broadcastLocked wakes every Wait caller. Caller must hold s.mu.
func (s *Store) broadcastLocked() {
	close(s.changed)
	s.changed = make(chan struct{})
}

// CreateParams describes a new approval request.
type CreateParams struct {
	Title       string
	Details     string
	Chat        string
	ChatID      int64
	ApproverID  int64
	Channel     string
	Destination string
	Timeout     time.Duration
}

// Create registers a pending request. The caller sends the Telegram
// message afterwards and records its ID with SetMessage.
func (s *Store) Create(p CreateParams) (Request, error) {
	if strings.TrimSpace(p.Title) == "" {
		return Request{}, fmt.Errorf("title is required")
	}
	if strings.TrimSpace(p.Chat) == "" || p.ChatID == 0 {
		return Request{}, fmt.Errorf("chat is required")
	}
	if p.ApproverID == 0 {
		return Request{}, fmt.Errorf("approver_id is required: only the user the request is sent to may decide it")
	}
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if timeout > MaxTimeout {
		timeout = MaxTimeout
	}
	id, err := newID()
	if err != nil {
		return Request{}, err
	}
	now := s.now().UTC()
	r := &Request{
		ID:          id,
		Title:       strings.TrimSpace(p.Title),
		Details:     strings.TrimSpace(p.Details),
		Chat:        p.Chat,
		ChatID:      p.ChatID,
		ApproverID:  p.ApproverID,
		Status:      StatusPending,
		Channel:     p.Channel,
		Destination: strings.TrimSpace(p.Destination),
		Text:        cardText(p),
		CreatedAt:   now,
		ExpiresAt:   now.Add(timeout),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests[r.ID] = r
	s.order = append(s.order, r.ID)
	if err := s.saveLocked(); err != nil {
		delete(s.requests, r.ID)
		s.order = s.order[:len(s.order)-1]
		return Request{}, err
	}
	s.broadcastLocked()
	return *r, nil
}

// cardText renders the card body for the delivery channel.
func cardText(p CreateParams) string {
	if p.Channel == "bot" {
		return BotMessageText(strings.TrimSpace(p.Title), strings.TrimSpace(p.Details), p.Destination)
	}
	return MessageText(strings.TrimSpace(p.Title), strings.TrimSpace(p.Details))
}

// HandleCallback records a decision from a bot glass-button click.
// Only the request's approver may decide; anyone else is ignored and
// the request stays pending.
func (s *Store) HandleCallback(id string, fromID int64, approved bool) (Request, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.requests[id]
	if !ok || r.Status != StatusPending {
		return Request{}, false
	}
	if s.expireLocked(r, s.now()) {
		_ = s.saveLocked()
		s.broadcastLocked()
		return *r, true
	}
	if fromID == 0 || fromID != r.ApproverID {
		return Request{}, false
	}
	now := s.now().UTC()
	if approved {
		r.Status = StatusApproved
	} else {
		r.Status = StatusDenied
	}
	r.DecidedAt = &now
	r.DecidedBy = fromID
	_ = s.saveLocked()
	s.broadcastLocked()
	return *r, true
}

// SetMessage records the Telegram message ID of the request message.
func (s *Store) SetMessage(id string, messageID int) (Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.requests[id]
	if !ok {
		return Request{}, ErrNotFound
	}
	r.MessageID = messageID
	if err := s.saveLocked(); err != nil {
		return Request{}, err
	}
	s.broadcastLocked()
	return *r, nil
}

// Fail removes a request whose Telegram message could not be sent, so
// a request the user never saw cannot be decided later.
func (s *Store) Fail(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.requests[id]; !ok {
		return
	}
	delete(s.requests, id)
	for i, oid := range s.order {
		if oid == id {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}
	_ = s.saveLocked()
	s.broadcastLocked()
}

// Get returns one request, expiring it first if its time has run out.
func (s *Store) Get(id string) (Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.requests[id]
	if !ok {
		return Request{}, ErrNotFound
	}
	if s.expireLocked(r, s.now()) {
		_ = s.saveLocked()
		s.broadcastLocked()
	}
	return *r, nil
}

// Wait long-polls until the request is decided or expired, ctx is
// done, or timeout passes. A timeout return is not an error: the
// request is returned still pending and the caller may wait again.
func (s *Store) Wait(ctx context.Context, id string, timeout time.Duration) (Request, error) {
	deadline := time.Now().Add(timeout)
	for {
		s.mu.Lock()
		r, ok := s.requests[id]
		if !ok {
			s.mu.Unlock()
			return Request{}, ErrNotFound
		}
		if s.expireLocked(r, s.now()) {
			_ = s.saveLocked()
			s.broadcastLocked()
		}
		if r.Status != StatusPending {
			out := *r
			s.mu.Unlock()
			return out, nil
		}
		changed := s.changed
		remaining := time.Until(deadline)
		s.mu.Unlock()
		if timeout <= 0 || remaining <= 0 {
			return s.Get(id)
		}
		timer := time.NewTimer(remaining)
		select {
		case <-ctx.Done():
			timer.Stop()
			return s.Get(id)
		case <-changed:
			timer.Stop()
		case <-timer.C:
			return s.Get(id)
		}
	}
}

// HandleReply records a decision from a Telegram reply. It returns
// the decided request and true only when the reply targets a pending
// request message, comes from that request's approver, and its text
// is an exact decision word. Anything else is ignored.
func (s *Store) HandleReply(chatID int64, replyToMessageID int, fromID int64, text string) (Request, bool) {
	approved, ok := ParseDecision(text)
	if !ok || replyToMessageID <= 0 {
		return Request{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range s.order {
		r := s.requests[id]
		if r.ChatID != chatID || r.MessageID != replyToMessageID {
			continue
		}
		if r.Status != StatusPending {
			return Request{}, false
		}
		if s.expireLocked(r, s.now()) {
			_ = s.saveLocked()
			s.broadcastLocked()
			return *r, true
		}
		if fromID == 0 || fromID != r.ApproverID {
			return Request{}, false
		}
		now := s.now().UTC()
		if approved {
			r.Status = StatusApproved
		} else {
			r.Status = StatusDenied
		}
		r.DecidedAt = &now
		r.DecidedBy = fromID
		_ = s.saveLocked()
		s.broadcastLocked()
		return *r, true
	}
	return Request{}, false
}

// ExpireDue marks every overdue pending request expired and returns
// the ones that changed, so the daemon can edit their messages.
func (s *Store) ExpireDue() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	var changed []Request
	for _, id := range s.order {
		r := s.requests[id]
		if s.expireLocked(r, now) {
			changed = append(changed, *r)
		}
	}
	if len(changed) > 0 {
		_ = s.saveLocked()
		s.broadcastLocked()
	}
	return changed
}

// expireLocked marks r expired when its deadline has passed.
// Caller must hold s.mu.
func (s *Store) expireLocked(r *Request, now time.Time) bool {
	if r.Status == StatusPending && !r.ExpiresAt.IsZero() && now.After(r.ExpiresAt) {
		r.Status = StatusExpired
		return true
	}
	return false
}

func newID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate approval id: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

// List returns requests in creation order, optionally filtered by
// status ("" = all). Pending requests past their expiry are expired.
func (s *Store) List(status Status) []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	var out []Request
	for _, id := range s.order {
		r := s.requests[id]
		if r == nil {
			continue
		}
		if s.expireLocked(r, now) {
			_ = s.saveLocked()
		}
		if status == "" || r.Status == status {
			out = append(out, *r)
		}
	}
	return out
}
