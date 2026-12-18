package client

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

// rateLimitMiddleware keeps GramAgent inside Telegram's anti-spam
// envelope:
//
//   - a minimum spacing between write-class methods (send, forward,
//     join, invite, edit, delete, ...), so an agent loop cannot burst;
//   - a small spacing between any two invokes;
//   - on FLOOD_WAIT, it waits the server-mandated duration (capped)
//     and retries, instead of hammering or failing the call.
//
// PEER_FLOOD is never retried: it means the account itself is
// spam-limited, and the caller must see that signal.
type rateLimitMiddleware struct {
	mu        sync.Mutex
	lastWrite time.Time
	lastAny   time.Time
}

const (
	writeMinInterval = 1200 * time.Millisecond
	anyMinInterval   = 120 * time.Millisecond
	floodWaitCap     = 180 * time.Second
	floodWaitRetries = 3
)

var writeMarkers = []string{
	"Send", "Forward", "Join", "Invite", "AddContact", "Create",
	"Edit", "Delete", "Pin", "Unpin", "React", "Ban", "Kick",
	"Promote", "Demote", "Restrict", "Set", "Update", "Upload",
	"Save", "Mark", "ReadHistory", "Typing", "Vote", "Install",
}

func isWriteMethod(input bin.Encoder) bool {
	name := fmt.Sprintf("%T", input)
	for _, m := range writeMarkers {
		if strings.Contains(name, m) {
			return true
		}
	}
	return false
}

func (r *rateLimitMiddleware) throttle(ctx context.Context, write bool) error {
	r.mu.Lock()
	now := time.Now()
	wait := time.Duration(0)
	if d := anyMinInterval - now.Sub(r.lastAny); d > wait {
		wait = d
	}
	if write {
		if d := writeMinInterval - now.Sub(r.lastWrite); d > wait {
			wait = d
		}
	}
	r.lastAny = now.Add(wait)
	if write {
		r.lastWrite = now.Add(wait)
	}
	r.mu.Unlock()
	if wait <= 0 {
		return nil
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (r *rateLimitMiddleware) Handle(next tg.Invoker) telegram.InvokeFunc {
	return func(ctx context.Context, input bin.Encoder, output bin.Decoder) error {
		write := isWriteMethod(input)
		var err error
		for attempt := 0; ; attempt++ {
			if err := r.throttle(ctx, write); err != nil {
				return err
			}
			err = next.Invoke(ctx, input, output)
			if err == nil {
				return nil
			}
			wait, ok := tgerr.AsFloodWait(err)
			if !ok || attempt >= floodWaitRetries {
				return err
			}
			if wait > floodWaitCap {
				return err
			}
			t := time.NewTimer(wait + time.Second)
			select {
			case <-ctx.Done():
				t.Stop()
				return ctx.Err()
			case <-t.C:
			}
		}
	}
}
