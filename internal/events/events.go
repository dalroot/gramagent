// Package events is the sink for real-time Telegram updates.
//
// Every new message the daemon receives is appended as one JSON line to
// events.jsonl and kept in a small in-memory ring buffer that the local
// API serves. Nothing is sent anywhere else.
//
// Each event has a stable ID ("<chatID>:<messageID>") so agents can
// page with a cursor (?after=<id>) and so the same message is never
// stored twice. On startup the ring is reloaded from events.jsonl, so
// recent events survive a daemon restart.
package events

import (
	"bufio"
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
	// ID is the stable unique ID: "<chatID>:<messageID>".
	ID        string    `json:"id"`
	Type      string    `json:"type"` // "new_message"
	Time      time.Time `json:"time"`
	ChatID    int64     `json:"chat_id"`
	ChatTitle string    `json:"chat_title,omitempty"`
	FromID    int64     `json:"from_id,omitempty"`
	FromName  string    `json:"from_name,omitempty"`
	MessageID int       `json:"message_id"`
	// ReplyTo is the message ID this message replies to, when it is
	// a threaded reply. Approval decisions arrive as replies.
	ReplyTo int    `json:"reply_to,omitempty"`
	Text    string `json:"text,omitempty"`
	// Media describes a non-text message: photo, video, sticker,
	// voice, audio, gif, document, location, contact, poll, service.
	Media string `json:"media,omitempty"`
	// MediaPath is the local file a bot media message was saved to.
	MediaPath string `json:"media_path,omitempty"`
	Caption   string `json:"caption,omitempty"`
	// CallbackData is the glass-button payload of a bot callback.
	CallbackData string `json:"callback_data,omitempty"`
	Out          bool   `json:"out"`
	// AutoRead is true when the daemon marked this message as read on
	// arrival (auto-read enabled and the read succeeded).
	AutoRead bool `json:"auto_read,omitempty"`
}

// eventID builds the stable ID for a chat/message pair.
func eventID(chatID int64, messageID int) string {
	return fmt.Sprintf("%d:%d", chatID, messageID)
}

// Sink appends events to a JSONL file and keeps the most recent ones
// in memory. Appends are deduplicated by event ID.
type Sink struct {
	mu      sync.Mutex
	path    string
	file    *os.File
	ring    []Event
	seen    map[string]struct{}
	maxRing int
}

// New opens (or creates) the JSONL file at path and reloads the most
// recent events into memory, so they survive a daemon restart. The
// file is created with 0600 permissions.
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
	s := &Sink{path: path, file: f, maxRing: maxRing, seen: map[string]struct{}{}}
	if err := s.reload(); err != nil {
		_ = f.Close()
		return nil, err
	}
	return s, nil
}

// reload reads the existing JSONL file and keeps the last maxRing
// events (deduplicated) in memory.
func (s *Sink) reload() error {
	f, err := os.Open(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("reload events file: %w", err)
	}
	defer f.Close()
	var all []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var ev Event
		if err := json.Unmarshal(line, &ev); err != nil {
			continue
		}
		if ev.ID == "" {
			ev.ID = eventID(ev.ChatID, ev.MessageID)
		}
		if _, dup := s.seen[ev.ID]; dup {
			continue
		}
		s.seen[ev.ID] = struct{}{}
		all = append(all, ev)
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("reload events file: %w", err)
	}
	if len(all) > s.maxRing {
		all = all[len(all)-s.maxRing:]
	}
	s.ring = all
	return nil
}

// Append records one event. A duplicate ID (same chat + message) is
// stored once: the second append is a no-op returning nil.
func (s *Sink) Append(ev Event) error {
	if ev.ID == "" {
		ev.ID = eventID(ev.ChatID, ev.MessageID)
	}
	data, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, dup := s.seen[ev.ID]; dup {
		return nil
	}
	if _, err := s.file.Write(append(data, '\n')); err != nil {
		return err
	}
	s.seen[ev.ID] = struct{}{}
	s.ring = append(s.ring, ev)
	if len(s.ring) > s.maxRing {
		for _, dropped := range s.ring[:len(s.ring)-s.maxRing] {
			delete(s.seen, dropped.ID)
		}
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

// After returns up to n events after the given cursor ID, oldest
// first. An unknown or expired cursor returns the most recent n
// events, so a polling agent never silently misses everything.
func (s *Sink) After(id string, n int) []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, ev := range s.ring {
		if ev.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		if n <= 0 || n > len(s.ring) {
			n = len(s.ring)
		}
		out := make([]Event, n)
		copy(out, s.ring[len(s.ring)-n:])
		return out
	}
	rest := s.ring[idx+1:]
	if n <= 0 || n > len(rest) {
		n = len(rest)
	}
	out := make([]Event, n)
	copy(out, rest[:n])
	return out
}

// Close flushes and closes the events file.
func (s *Sink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.file.Close()
}

// mediaKind describes a message's attachment for the event log.
func mediaKind(media tg.MessageMediaClass) string {
	switch m := media.(type) {
	case nil:
		return ""
	case *tg.MessageMediaPhoto:
		return "photo"
	case *tg.MessageMediaDocument:
		doc, ok := m.Document.(*tg.Document)
		if !ok {
			return "document"
		}
		for _, attr := range doc.Attributes {
			switch a := attr.(type) {
			case *tg.DocumentAttributeSticker:
				_ = a
				return "sticker"
			case *tg.DocumentAttributeVideo:
				if a.RoundMessage {
					return "video_note"
				}
				return "video"
			case *tg.DocumentAttributeAudio:
				if a.Voice {
					return "voice"
				}
				return "audio"
			case *tg.DocumentAttributeAnimated:
				return "gif"
			}
		}
		return "document"
	case *tg.MessageMediaGeo:
		return "location"
	case *tg.MessageMediaContact:
		return "contact"
	case *tg.MessageMediaPoll:
		return "poll"
	case *tg.MessageMediaWebPage:
		return "webpage"
	case *tg.MessageMediaGame:
		return "game"
	case *tg.MessageMediaInvoice:
		return "invoice"
	default:
		return "media"
	}
}

// NewMessageEvent converts a gotd new-message update into an Event.
// It returns false when the update carries no readable message
// (empty message). Text messages, media messages without a caption
// and service messages all produce events.
func NewMessageEvent(u *tg.UpdateNewMessage, e tg.Entities) (Event, bool) {
	return messageEvent(u.Message, e)
}

// NewChannelMessageEvent converts a new channel message update.
func NewChannelMessageEvent(u *tg.UpdateNewChannelMessage, e tg.Entities) (Event, bool) {
	return messageEvent(u.Message, e)
}

func messageEvent(m tg.MessageClass, e tg.Entities) (Event, bool) {
	switch msg := m.(type) {
	case *tg.Message:
		ev := Event{
			Type:      "new_message",
			Time:      time.Unix(int64(msg.Date), 0).UTC(),
			MessageID: msg.ID,
			Text:      msg.Message,
			Media:     mediaKind(msg.Media),
			Out:       msg.Out,
			ChatID:    peerID(msg.PeerID),
			FromID:    peerID(msg.FromID),
		}
		if h, ok := msg.ReplyTo.(*tg.MessageReplyHeader); ok {
			ev.ReplyTo = h.ReplyToMsgID
		}
		ev.ID = eventID(ev.ChatID, ev.MessageID)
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
	case *tg.MessageService:
		ev := Event{
			Type:      "new_message",
			Time:      time.Unix(int64(msg.Date), 0).UTC(),
			MessageID: msg.ID,
			Media:     "service",
			Out:       msg.Out,
			ChatID:    peerID(msg.PeerID),
			FromID:    peerID(msg.FromID),
		}
		ev.ID = eventID(ev.ChatID, ev.MessageID)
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
	default:
		return Event{}, false
	}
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
