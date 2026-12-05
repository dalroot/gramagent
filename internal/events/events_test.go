package events

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gotd/td/tg"
)

func TestSinkAppendDedupAndRecent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "events.jsonl")
	s, err := New(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	ev1 := Event{Type: "new_message", Time: time.Now().UTC(), ChatID: 7, MessageID: 1, Text: "hi"}
	ev2 := Event{Type: "new_message", Time: time.Now().UTC(), ChatID: 7, MessageID: 2, Text: "yo"}
	if err := s.Append(ev1); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if err := s.Append(ev2); err != nil {
		t.Fatalf("Append: %v", err)
	}
	// Same chat + message again: stored once.
	if err := s.Append(ev1); err != nil {
		t.Fatalf("Append dup: %v", err)
	}
	recent := s.Recent(10)
	if len(recent) != 2 {
		t.Fatalf("Recent must have 2 events after a dup append, got %d", len(recent))
	}
	if recent[0].ID != "7:1" || recent[1].ID != "7:2" {
		t.Fatalf("event IDs wrong: %+v", recent)
	}
	// The file holds exactly two lines.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := 0
	for _, b := range data {
		if b == '\n' {
			lines++
		}
	}
	if lines != 2 {
		t.Fatalf("events file must have 2 lines, got %d", lines)
	}
}

func TestSinkReloadSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "events.jsonl")
	s, err := New(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		if err := s.Append(Event{Type: "new_message", ChatID: 5, MessageID: i, Text: "m"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	// New sink on the same file reloads the ring.
	s2, err := New(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	recent := s2.Recent(10)
	if len(recent) != 3 {
		t.Fatalf("reloaded ring must have 3 events, got %d", len(recent))
	}
	// A duplicate after reload is still deduped.
	if err := s2.Append(Event{Type: "new_message", ChatID: 5, MessageID: 2, Text: "m"}); err != nil {
		t.Fatal(err)
	}
	if got := len(s2.Recent(10)); got != 3 {
		t.Fatalf("dup after reload must stay 3 events, got %d", got)
	}
}

func TestSinkAfterCursor(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "events.jsonl")
	s, err := New(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i := 1; i <= 5; i++ {
		if err := s.Append(Event{Type: "new_message", ChatID: 1, MessageID: i}); err != nil {
			t.Fatal(err)
		}
	}
	after := s.After("1:2", 10)
	if len(after) != 3 || after[0].MessageID != 3 || after[2].MessageID != 5 {
		t.Fatalf("After(1:2) must return messages 3-5, got %+v", after)
	}
	limited := s.After("1:2", 2)
	if len(limited) != 2 || limited[1].MessageID != 4 {
		t.Fatalf("After(1:2, 2) must return messages 3-4, got %+v", limited)
	}
	// Unknown cursor returns the most recent events.
	unknown := s.After("9:9", 2)
	if len(unknown) != 2 || unknown[1].MessageID != 5 {
		t.Fatalf("unknown cursor must return the latest events, got %+v", unknown)
	}
	// Cursor at the last event returns nothing.
	if got := s.After("1:5", 10); len(got) != 0 {
		t.Fatalf("After(last) must be empty, got %+v", got)
	}
}

func TestNewMessageEventMedia(t *testing.T) {
	// Photo without a caption: previously dropped, now an event.
	ev, ok := NewMessageEvent(&tg.UpdateNewMessage{
		Message: &tg.Message{
			ID:     11,
			Date:   1700000000,
			PeerID: &tg.PeerUser{UserID: 7},
			Media:  &tg.MessageMediaPhoto{},
		},
	}, tg.Entities{Users: map[int64]*tg.User{7: {ID: 7, FirstName: "A"}}})
	if !ok {
		t.Fatalf("media message without text must produce an event")
	}
	if ev.Media != "photo" || ev.ID != "7:11" {
		t.Fatalf("media event wrong: %+v", ev)
	}

	// Voice message via document attributes.
	ev, ok = NewMessageEvent(&tg.UpdateNewMessage{
		Message: &tg.Message{
			ID:     12,
			Date:   1700000000,
			PeerID: &tg.PeerUser{UserID: 7},
			Media: &tg.MessageMediaDocument{
				Document: &tg.Document{Attributes: []tg.DocumentAttributeClass{
					&tg.DocumentAttributeAudio{Voice: true},
				}},
			},
		},
	}, tg.Entities{})
	if !ok || ev.Media != "voice" {
		t.Fatalf("voice message must produce a voice event, got %+v / %v", ev, ok)
	}

	// Plain text message still works.
	ev, ok = NewMessageEvent(&tg.UpdateNewMessage{
		Message: &tg.Message{
			ID:      13,
			Date:    1700000000,
			PeerID:  &tg.PeerUser{UserID: 7},
			Message: "hello",
		},
	}, tg.Entities{})
	if !ok || ev.Text != "hello" || ev.Media != "" {
		t.Fatalf("text message event wrong: %+v / %v", ev, ok)
	}

	// Empty message: no event.
	if _, ok := NewMessageEvent(&tg.UpdateNewMessage{
		Message: &tg.MessageEmpty{ID: 14},
	}, tg.Entities{}); ok {
		t.Fatalf("empty message must not produce an event")
	}
}
