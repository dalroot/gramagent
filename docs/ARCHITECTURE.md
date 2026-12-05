# Architecture

## Overview

GramAgent is a single Go binary with two modes:

- **One-shot CLI** — each command opens its own MTProto connection,
  does one thing, and exits. No daemon needed.
- **Daemon** — one persistent MTProto connection plus a local HTTP API
  and a real-time event feed.

```
                        ┌──────────────┐
  CLI (one-shot) ──────▶│  gotd/td     │── MTProto ──▶ Telegram
                        │  telegram.   │
  Daemon ──▶ updates ──▶│  Client      │
  Manager ─▶ events     │              │
  API ─────▶ client ────▶│              │
                        └──────────────┘
```

## Packages

### `cmd/gramagent`

Flag parsing and dispatch only. No Telegram logic lives here. Each
command builds a `config.Config`, then either a one-shot client
(`openClient`) or the daemon. Machine commands print JSON; errors go
to stderr with a non-zero exit, except `status`, which always exits 0.

### `internal/config`

Loads configuration from environment variables, falling back to
`~/.config/gramagent/.env` (simple `KEY=VALUE` parser, no external
dependency). On first run it generates a random 32-byte hex API token
and stores it in `.env` (0600). It refuses non-loopback API addresses
(`ValidateAddr`). Secrets are never logged.

### `internal/session`

Thin wrapper around gotd's `session.FileStorage` (which already writes
0600). Ensures the parent directory exists (0700) and reports whether
a session file exists, so commands can fail early with a helpful
message instead of attempting a doomed login.

### `internal/client`

The only package that talks to gotd directly (besides `auth` and
`daemon`). It owns:

- `New` — builds `telegram.NewClient` with `SessionStorage`,
  `UpdateHandler` (nil for one-shots, the updates manager for the
  daemon) and a `DeviceConfig` identifying as GramAgent.
- `Start` / `Run` / `Close` — lifecycle. `Run` is the daemon path;
  `Start` is the one-shot path.
- `Status` — `auth.Client.Status`, the source of truth for
  "are we logged in".
- `Self` — `Client.Self`.
- `Dialogs` — raw `MessagesGetDialogs`, parsed into `Dialog` values
  (user/bot/chat/channel, title, username, unread, last message).
- `History` — peer resolution via `message.Sender.Resolve` +
  `AsInputPeer`, then raw `MessagesGetHistory`, parsed into `Message`.
- `Send` — `message.Sender.Resolve(...).CloneBuilder().Text(...)`,
  with the sent message ID extracted from the returned updates
  (best effort; 0 if Telegram did not report one).

Public types (`User`, `Dialog`, `Message`) are plain JSON structs so
the API and CLI can share them.

### `internal/auth`

Interactive login flows, run once by an operator:

- `PhoneLogin` — `auth.NewFlow` with `auth.Constant(phone, password,
  codePrompt)`. The 2FA password is read with hidden terminal input
  (`golang.org/x/term`); the login code is read as a line.
- `QRLogin` — `qrlogin.NewQR` + `QR.Auth` with a `show` callback that
  prints the login URL. Requires a `tg.UpdateDispatcher` as the
  client's update handler so the login-token update is delivered.

Neither flow is ever called by the daemon.

### `internal/events`

`Sink` appends `Event` values as JSON lines to `events.jsonl`
(0600) and keeps the last 500 in a mutex-guarded ring buffer.
`NewMessageEvent` / `NewChannelMessageEvent` convert gotd updates
using `tg.Entities` for sender/chat names. The sink is the only
writer of the events file.

### `internal/api`

`net/http` server on 127.0.0.1 only. Every request must carry
`Authorization: Bearer <token>` (constant-time comparison). Handlers
are thin: validate input, call `client` with a timeout context,
encode the JSON envelope. The server shuts down gracefully on
context cancellation.

### `internal/daemon`

Wiring only: config validation → event sink → session storage →
update dispatcher (wired to the sink) → updates manager → client →
`client.Run` → auth check → API server in a goroutine → blocking
`updates.Manager.Run`. If the session is missing or unauthorized it
returns a plain error telling the operator to run `gramagent login`.

## Data flow

```
Telegram ──updates──▶ dispatcher ──▶ events.Sink ──▶ events.jsonl
                                                  └─▶ ring ──▶ GET /events

Agent ──HTTP──▶ api.Server ──▶ client ──▶ gotd ──▶ Telegram
```

## Concurrency

- gotd owns the MTProto connection and its reconnect loop; the daemon
  never reconnects manually.
- The API server runs in a goroutine; shutdown is driven by the
  daemon context (SIGINT/SIGTERM).
- The event sink's mutex guards the file and the ring buffer. Handlers
  never block the update loop (append is a single file write).

## Error handling

- Telegram RPC errors are returned as-is to the caller; the API maps
  them to `{"ok": false, "error": {...}}` with HTTP 503.
- Flood waits surface as errors; nothing retries them automatically
  in the MVP (a rate-limited outbound queue is phase 2).
- A missing/invalid session is a startup error with a human message,
  never a retry loop.

## Dependencies

- `github.com/gotd/td` v0.170.0 — MTProto client
- `golang.org/x/term` — hidden password prompt

Everything else is the Go standard library.
