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

It also owns the user proxy setting (`proxy.json`, 0600, in the config
directory): `LoadProxy` / `SaveProxy` / `Validate`, with
`GRAMAGENT_PROXY_TYPE` (+ `_HOST`, `_PORT`, `_USER`, `_PASS`,
`_SECRET`) as environment overrides. Secrets are never printed —
`ProxyConfig.View()` exposes only `has_password` / `has_secret` flags.
Portable layout: when a `tdata/` directory exists next to the
executable, `DefaultConfigDir` / `DefaultDataDir` both return it, so
all state (session, `.env`, `proxy.json`, events) lives in one folder.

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
  daemon), the DC resolver from the user proxy setting (see Proxy
  below), and a `DeviceConfig` identifying as GramAgent.
- `Start` / `Run` / `Close` — lifecycle. `Run` is the daemon path;
  `Start` is the one-shot path.
- `Status` — `auth.Client.Status`, the source of truth for
  "are we logged in".
- `Self` — `Client.Self`.
- `Dialogs` — raw `MessagesGetDialogs`, parsed into `Dialog` values
  (user/bot/chat/channel, title, username, unread, last message).
- `History` — peer resolution, then raw `MessagesGetHistory`, parsed
  into `Message`. Reading marks the chat as read (`MessagesReadHistory`,
  best effort) — exactly like opening it in a client.
- `Send` — `message.Sender.To(...).CloneBuilder().Text(...)`, with the
  sent message ID extracted from the returned updates (best effort; 0
  if Telegram did not report one).
- `SendPhoto` — upload via gotd's `uploader`, then
  `CloneBuilder().UploadedPhoto(...)` with an optional caption.
- `ResolvePeer` / `resolveByID` — username, phone, `t.me/` link, or a
  numeric chat ID (looked up in the dialog list, where the access hash
  is known — the sender resolver would otherwise treat a bare number
  as a phone number).
- Settings (`settings.go`) — the full account snapshot plus profile,
  username, privacy, notify, block/unblock, session revoke and profile
  photo writes. Two-factor password change (SRP) is intentionally not
  here (see ROADMAP).
- Proxy (`proxy.go`, `proxy_link.go`) — see Proxy below.

Public types (`User`, `Dialog`, `Message`, settings types) are plain
JSON structs so the API and CLI can share them.

### Proxy

Two layers, both in `internal/client/proxy.go`:

- **Egress proxy** (`proxyDial`) — the proxy from the environment
  (`GRAMAGENT_PROXY`, then `ALL_PROXY` / `HTTP_PROXY`), spoken via
  HTTP CONNECT (`httpConnectDial`). `golang.org/x/net/proxy` cannot do
  this: it only knows SOCKS, so an `http://` proxy URL would silently
  fall back to a direct dial — which this environment's egress kills
  after the MTProto handshake. `noProxyMatch` honors `NO_PROXY`.
- **User proxy** (`layeredDial` + `resolverForProxy`) — the setting
  from `proxy.json`, layered on top of the egress dial: SOCKS5 via
  `x/net/proxy` (optional auth), HTTP via CONNECT through the user
  proxy (auth from username/password), MTProto via gotd's native
  `dcs.MTProxy` resolver (secret parsed by `mtproxy.ParseSecret`:
  simple, `dd`-secured, `ee`-TLS). With type `none` the resolver is
  exactly the old wiring: Plain with `proxyDial`.
- `ParseProxyLink` (`proxy_link.go`) parses `t.me/proxy`,
  `t.me/socks`, `tg://proxy` and `tg://socks` share links, validated
  before they are saved.
- `TestProxyConnection` builds a throwaway client with the given
  proxy and performs the full MTProto handshake (auth-key creation)
  against Telegram, on a temporary session file. It never logs in.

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
context cancellation. Routes: `/status`, `/whoami`, `/chats`, `/read`,
`/send`, `/send-photo`, `/send-video`, `/proxy*` (show/set/clear/test/import),
`/settings*` (snapshot, profile, username, privacy, notify, block,
unblock, revoke-session, photo), `/events` — see [API.md](API.md).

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

- `github.com/gotd/td` v0.170.0 — MTProto client (Layer 236)
- `golang.org/x/net` — SOCKS5 proxy (`proxy.SOCKS5`)
- `golang.org/x/term` — hidden password prompt

Everything else is the Go standard library.

## Gotchas learned while building

- **Direct MTProto dials die silently here.** This VM's egress kills a
  direct TCP dial after the MTProto handshake, and gotd retries
  forever with no error. Diagnose with `strace`; the fix is the HTTP
  CONNECT dialer in `proxy.go`.
- **`x/net/proxy` only knows SOCKS.** An `http://` proxy URL passed to
  it silently falls back to a direct dial. HTTP proxies need the
  hand-written CONNECT dialer.
- **gotd retries failed dials until the context deadline.** A dead
  proxy therefore surfaces as "context deadline exceeded", not as a
  connection error — the dial-path unit tests (`proxy_dial_test.go`)
  call the dialer directly to prove which proxy was tried.
- **A bare number is a phone number to the sender resolver.** Numeric
  chat IDs must be resolved from the dialog list (`resolveByID`),
  where the access hash is known.
- **Reading does not mark as read by itself.** `History` must call
  `MessagesReadHistory` explicitly, best effort, or messages stay
  unread ("secretly seen").
- **`go build ./...` does not write the binary.** Rebuild with
  `go build -o gramagent ./cmd/gramagent`.
- **`/tmp` is a 512M tmpfs.** Builds need
  `GOTMPDIR=$HOME/.cache/go-tmp`.
- **A bare 4-byte handshake gets no DC answer.** The known-failing
  `TestProxyDialTelegram` times out on read — that is expected, not a
  dialer failure; do not "fix" it by retrying.
