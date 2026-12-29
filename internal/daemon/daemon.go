// Package daemon wires the always-on GramAgent process: one persistent
// MTProto connection, a real-time update feed into the event sink, and
// the local HTTP API for agents.
//
// The daemon never logs in by itself. If the session is missing or
// invalid it exits with a clear error telling the operator to run
// `gramagent login` first.
package daemon

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/gotd/td/telegram/updates"
	"github.com/gotd/td/tg"

	"github.com/dalroot/gramagent/internal/api"
	"github.com/dalroot/gramagent/internal/approvals"
	"github.com/dalroot/gramagent/internal/botconn"
	"github.com/dalroot/gramagent/internal/client"
	"github.com/dalroot/gramagent/internal/config"
	"github.com/dalroot/gramagent/internal/events"
	"github.com/dalroot/gramagent/internal/session"
)

// Run starts the daemon and blocks until ctx is cancelled.
func Run(ctx context.Context, cfg config.Config) error {
	if err := cfg.ValidateAddr(); err != nil {
		return err
	}
	if !cfg.Configured() {
		return fmt.Errorf("telegram API credentials are not configured (set GRAMAGENT_APP_ID and GRAMAGENT_APP_HASH)")
	}
	if !session.Exists(cfg.SessionPath) {
		return fmt.Errorf("no session at %s: run `gramagent login` first", cfg.SessionPath)
	}

	sink, err := events.New(cfg.EventsPath, 500)
	if err != nil {
		return err
	}
	defer sink.Close()

	approvalStore, err := approvals.NewStore(cfg.ApprovalsPath)
	if err != nil {
		return err
	}
	botSettings, err := botconn.NewSettingsStore(cfg.BotSettingsPath)
	if err != nil {
		return err
	}

	storage, err := session.NewFileStorageWithPassphrase(cfg.SessionPath, cfg.SessionPassphrase)
	if err != nil {
		return err
	}

	// The client is assigned below (client.New); the update handlers
	// run only after it starts, so the closure always sees a live
	// client.
	var c *client.Client
	// botService is built once the client exists; the dispatcher
	// feeds it approval-card replies.
	var botService *botconn.Service

	// autoRead marks one new incoming message as read when auto-read
	// is enabled. It is best effort by design: any failure is logged
	// and never breaks the event loop. It returns true when the
	// message was marked as read.
	autoRead := func(ctx context.Context, e tg.Entities, m tg.MessageClass) bool {
		if c == nil {
			return false
		}
		enabled, err := config.LoadAutoRead(cfg.AutoReadPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gramagent: auto-read: cannot read setting: %v\n", err)
			return false
		}
		if !enabled {
			return false
		}
		peer, id, out, ok := client.ReadTarget(m)
		if !ok || out || id <= 0 {
			return false
		}
		inputPeer, ok := client.InputPeerForMessage(peer, e)
		if !ok {
			return false
		}
		readCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if err := c.MarkRead(readCtx, inputPeer, id); err != nil {
			fmt.Fprintf(os.Stderr, "gramagent: auto-read: mark read failed (chat %d msg %d): %v\n", peerID(peer), id, err)
			return false
		}
		return true
	}

	dispatcher := tg.NewUpdateDispatcher()
	dispatcher.OnNewMessage(func(ctx context.Context, e tg.Entities, u *tg.UpdateNewMessage) error {
		read := autoRead(ctx, e, u.Message)
		if ev, ok := events.NewMessageEvent(u, e); ok {
			ev.AutoRead = read
			if err := sink.Append(ev); err != nil {
				fmt.Fprintf(os.Stderr, "gramagent: events: append failed: %v\n", err)
			}
			// A «تأیید»/«رد» reply decides its approval card.
			if botService != nil {
				botService.HandleAccountMessage(ctx, ev)
			}
		}
		return nil
	})
	dispatcher.OnNewChannelMessage(func(ctx context.Context, e tg.Entities, u *tg.UpdateNewChannelMessage) error {
		read := autoRead(ctx, e, u.Message)
		if ev, ok := events.NewChannelMessageEvent(u, e); ok {
			ev.AutoRead = read
			if err := sink.Append(ev); err != nil {
				fmt.Fprintf(os.Stderr, "gramagent: events: append failed: %v\n", err)
			}
		}
		return nil
	})

	upd := updates.New(updates.Config{Handler: dispatcher})

	c, err = client.New(cfg, storage, upd)
	if err != nil {
		return err
	}

	return c.Run(ctx, func(ctx context.Context) error {
		st, err := c.Status(ctx)
		if err != nil {
			return fmt.Errorf("authorization check failed: %w", err)
		}
		if !st.Authorized {
			return fmt.Errorf("session is not authorized: run `gramagent login` first")
		}
		self, err := c.Self(ctx)
		if err != nil {
			return fmt.Errorf("cannot read own account: %w", err)
		}
		_ = self // self is used by the API via /whoami; keep for logging below.

		botService = botconn.NewService(botSettings, approvalStore, c, sink, cfg.BotTokenPath)
		botService.ConfigurePanel("", cfg.PhotoDirs)
		botService.Start(ctx)
		defer botService.Stop()
		go func() {
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					botService.ExpireDue(ctx)
				}
			}
		}()

		srv := api.New(cfg.APIAddr, cfg.APIToken, c, sink, cfg.ProxyPath, cfg.AutoReadPath, cfg.AllowlistPath, cfg.AuditPath, approvalStore, botService)
		apiErr := make(chan error, 1)
		go func() { apiErr <- srv.Start(ctx) }()

		// Block on the updates manager; it returns when ctx is done.
		runErr := upd.Run(ctx, c.API(), self.ID, updates.AuthOptions{})
		select {
		case err := <-apiErr:
			if err != nil {
				return fmt.Errorf("api server: %w", err)
			}
			return runErr
		default:
			return runErr
		}
	})
}

// peerID extracts the numeric ID from a peer (for logging only).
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
