# GramAgent — plan (Go edition)

> Version 2 — 2026-12-04. Supersedes the Python/Telethon draft.
> Goal: an independent, unofficial Telegram client for AI agents,
> open source in the future. Always-on daemon, headless, acts as a
> real Telegram user account over MTProto.

## 1. Goal

A small service that:

- Holds one persistent connection to Telegram under the user's own
  account (a standard MTProto session, like Telegram Desktop — a
  separate session alongside the phone and desktop apps).
- Exposes a simple local API so agents can use Telegram without ever
  seeing Telegram credentials or logging in per call.
- Behaves like a human: reads and sends messages, creates and manages
  channels, creates bots and works with them.
- Is distributable as a single static binary and open-sourced later.

## 2. Decisions (locked)

| Decision | Choice | Why |
|---|---|---|
| Language | **Go** | Single static binary, easy cross-compile, fast builds, good for open-source contributors. Chosen over Python (personal daemon) and Rust (grammers less mature, slower builds) now that the goal is a distributable open-source client. |
| MTProto library | **gotd/td v0.170.0** | Most mature Go MTProto implementation, actively maintained, full API coverage, auto-reconnect, pluggable session storage. |
| Name | **GramAgent** | Agentgram, Aigram and TeleAgent are all taken by other projects (checked on GitHub, 2026-12-04); none of them is a dedicated AI Telegram client, but the names collide. GramAgent is free. |
| Module | `github.com/dalroot/gramagent` | |
| License | MIT | Changeable later; noted in the build report. |
| Session | gotd `FileStorage`, 0600 | Standard MTProto auth key. Fresh login (phone code or QR) on a **dedicated phone number** — never test on the main account. |

## 3. Principles

- **Lightweight:** one daemon + a few packages. No web panel, no UI, no database.
- **Headless:** no GUI. CLI + local HTTP API only.
- **Always on:** systemd service, auto-restart, auto-reconnect.
- **Human-like:** short random delays, flood-wait respected, read receipts, no bulk actions.
- **Secure:** localhost-only API, random Bearer token (0600), session 0600, credentials never logged or returned by the API.

## 4. Architecture

```
            ┌─────────────────────────────┐
            │  Agents (Muse, scripts…)    │
            └──────────────┬──────────────┘
                           │ HTTP + Bearer token (localhost only)
                           ▼
            ┌─────────────────────────────┐
            │   gramagent daemon (Go)     │
            │  - one MTProto connection   │
            │  - updates.Manager → events │
            │  - local HTTP API :8089     │
            └──────────────┬──────────────┘
                           │ MTProto (gotd/td)
                           ▼
                       Telegram
```

Components:

| Component | File | Role |
|---|---|---|
| CLI | `cmd/gramagent/main.go` | login, daemon, status, whoami, chats, read, send, send-photo, proxy, settings, events, version |
| config | `internal/config/` | env + `.env`, token generation, loopback validation, proxy setting (`proxy.json`) |
| session | `internal/session/` | `FileStorage` wrapper, 0600, parent dir 0700 |
| client | `internal/client/` | gotd wrapper: Status, Self, Dialogs, History (marks read), Send, SendPhoto, ResolvePeer, Settings, proxy dialers + link parser |
| auth | `internal/auth/` | phone-code flow, QR flow (hidden 2FA prompt via x/term) |
| api | `internal/api/` | HTTP server, Bearer auth, JSON envelope |
| events | `internal/events/` | JSONL sink + ring buffer, `UpdateNewMessage` → `Event` |
| daemon | `internal/daemon/` | wiring: client + dispatcher + updates manager + API |

## 5. Features

### MVP (implemented, live-tested 2026-12-05)

- Phone-code login and QR login (interactive, once, creates the session)
- `status` (works without credentials), `whoami`, `chats`, `read`, `send`, `send-photo`
- Reading a chat marks it as read, like a human client
- Full account settings, read + write (profile, username, privacy,
  notifications, sessions, blocked users, profile photo; 2FA status read-only)
- Proxy support: SOCKS5, HTTP, MTProto + share-link import + connectivity test
- Daemon: persistent connection, updates manager, real-time new-message
  events to `events.jsonl` + in-memory ring
- Local API: `GET /status`, `GET /whoami`, `GET /chats`, `GET /read`,
  `POST /send`, `POST /send-photo`, `/proxy` (+ `/clear`, `/test`,
  `/import`), `/settings` (+ `/profile`, `/username`, `/privacy`,
  `/notify`, `/block`, `/unblock`, `/revoke-session`, `/photo`,
  `/photo-delete`), `GET /events` — all Bearer-token authenticated
- Graceful shutdown on SIGINT/SIGTERM; gotd auto-reconnect
- systemd unit (`gramagent.service`)
- Bot created via BotFather from the account (@GramAgentClientBot)

### Phase 2 (structure ready, not implemented)

- Channel/group creation and settings (title, about, photo, admins,
  invite links, slow mode) — `tg` has `channels.*` methods; add to
  `internal/client` behind new API endpoints
- BotFather automation (`/newbot` conversation) — needs a small
  state-machine over the client; token storage 0600
- Media download — upload is done (gotd `uploader`); `downloader` remains
- Message search, edit, delete, forward, reactions
- Event filters (watch only selected chats) and event webhooks
- Flood-wait-aware outbound queue (rate limiter middleware)
- Event store with cursor/acknowledgment/dedup (MCP server is phase 3)

### Not planned

- Voice/video calls (gotd has a `calls` package, but out of scope)
- Secret chats (not visible to MTProto user clients by design)
- Any spam/bulk feature — deliberately excluded

## 6. Session — standard, like Telegram Desktop

- The session is a standard MTProto authorization: auth key + user id,
  stored by gotd's `FileStorage` (0600).
- It appears in Telegram's active-sessions list as its own session
  (device "GramAgent"), next to the phone and desktop sessions.
- If the session is ever invalidated, the daemon stops with a clear
  error instead of retrying logins (which risks a lockout). The
  operator re-runs `gramagent login`.

## 7. Real-time

- gotd `updates.Manager` with a `tg.UpdateDispatcher`: `OnNewMessage`
  and `OnNewChannelMessage` handlers convert updates to `Event` and
  append them to `events.jsonl` (one JSON line each) and the ring
  buffer served by `GET /events`.
- Update state storage defaults to in-memory; on restart the manager
  re-syncs with `getDifference`. (A persistent state store is a
  phase-2 option.)

## 8. API

All on `127.0.0.1:8089`, `Authorization: Bearer <token>`. JSON
envelope: `{"ok": true, ...}` or
`{"ok": false, "error": {"code", "message"}}`. Full reference:
[docs/API.md](docs/API.md).

## 9. Human-like behaviour (anti-ban)

- No bulk messaging, no mass adds, no scraping.
- Flood waits are respected (gotd surfaces them as errors; the daemon
  does not hammer through them).
- Read receipts and natural pacing are the default; a rate-limited
  outbound queue is planned for phase 2.

## 10. Security

- API binds loopback only (config rejects anything else).
- Random 32-byte hex Bearer token, stored in `.env` (0600).
- `api_id`/`api_hash` default to the GramAgent app's own credentials
  (in source, like Telegram Desktop); overrides come from env/`.env`,
  never logged, never returned by the API, never stored in git
  (`.gitignore` covers `.env`, session files, `events.jsonl`, binaries).
- Session file 0600, config dir 0700. Portable layout: when a `tdata`
  directory exists next to the executable, all state (session, `.env`,
  events) lives there, like Telegram Desktop portable.

## 11. Build & verify

```sh
go build ./...   # must be green
go vet ./...     # must be clean
gofmt -l .       # must be empty
./gramagent --help
./gramagent status   # no credentials: JSON, logged_in=false, exit 0
```

Go lives at `~/.local/go` (home persists; `/usr/local` does not).
Note: `/tmp` is a 512M tmpfs — set `GOTMPDIR=$HOME/.cache/go-tmp`
when building, or the gotd build runs out of temp space.

## 12. File layout

```
gramagent/
├── cmd/gramagent/main.go
├── internal/
│   ├── config/   internal/session/  internal/client/
│   ├── auth/     internal/api/      internal/events/
│   ├── daemon/   internal/version/
├── docs/ARCHITECTURE.md  docs/API.md
├── README.md  PLAN.md  LICENSE  .gitignore  gramagent.service
└── go.mod  go.sum
```
