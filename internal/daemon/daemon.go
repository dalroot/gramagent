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

	"github.com/gotd/td/telegram/updates"
	"github.com/gotd/td/tg"

	"github.com/dalroot/gramagent/internal/api"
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

	storage, err := session.NewFileStorage(cfg.SessionPath)
	if err != nil {
		return err
	}

	dispatcher := tg.NewUpdateDispatcher()
	dispatcher.OnNewMessage(func(ctx context.Context, e tg.Entities, u *tg.UpdateNewMessage) error {
		if ev, ok := events.NewMessageEvent(u, e); ok {
			_ = sink.Append(ev)
		}
		return nil
	})
	dispatcher.OnNewChannelMessage(func(ctx context.Context, e tg.Entities, u *tg.UpdateNewChannelMessage) error {
		if ev, ok := events.NewChannelMessageEvent(u, e); ok {
			_ = sink.Append(ev)
		}
		return nil
	})

	upd := updates.New(updates.Config{Handler: dispatcher})

	c, err := client.New(cfg, storage, upd)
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

		srv := api.New(cfg.APIAddr, cfg.APIToken, c, sink, cfg.ProxyPath)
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
