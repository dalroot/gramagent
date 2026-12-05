# GramAgent — Roadmap

The plan for turning GramAgent from an MVP into the full Telegram client
for AI agents. Status as of 2026-12-05.

## Phase 1 — Full client (MVP) — Done and live-tested

The core client: a stable, always-on MTProto connection with the essential
operations an agent needs.

- [x] Phone-code and QR login, persistent session (`0600`)
- [x] Always-on daemon with graceful shutdown
- [x] `status`, `whoami`, list chats, read, send, send-photo (CLI + HTTP API)
- [x] Reading a chat marks it as read (verified live: unread 5 → 0)
- [x] Full account settings, read + write (profile, username, privacy,
  notifications, sessions, blocked users, profile photo; 2FA status read-only)
- [x] Proxy support: SOCKS5, HTTP, MTProto + `t.me/proxy` / `t.me/socks`
  link import + connectivity test (dead-proxy dial proof, reconnect after clear)
- [x] Real-time new-message events (JSONL sink + ring buffer)
- [x] Local HTTP API on `127.0.0.1:8089`, Bearer-token auth
- [x] README, architecture + API docs, MIT license, systemd unit
- [x] `go build`, `go vet`, `gofmt` clean
- [x] Live-tested against a real Telegram account (dedicated number,
  2026-12-05); bot @GramAgentClientBot created via BotFather

Not yet done in this phase: nothing — the MVP is complete. The remaining
work is phases 2–5.

## Phase 2 — Reliable events + access control — Done 2026-12-05

No message lost, none processed twice — even across restarts — and
the daemon's full session is locked down. Fixed in response to an
external review of the repo (all findings) plus two live-found items.

- [x] Event store with a stable, persistent cursor: every event has a
  stable ID (`<chat_id>:<message_id>`); `GET /events` supports
  `?after=<id>` + `limit` and returns a cursor
- [x] Deduplication on append (same chat + message ID stored once)
- [x] Recovery: the in-memory ring reloads from `events.jsonl` on
  startup, so events survive a daemon restart
- [x] Media-only messages emit events too (photo/video/sticker/voice/
  document/… with a `media` field); `sink.Append` errors are logged,
  not ignored
- [x] Chat allowlist (`allowlist.json`, 0600; empty = allow all),
  enforced on `/read`, `/send`, `/send-photo`, `/settings/block`,
  `/settings/unblock` — API + CLI (`allowlist show|add|remove`)
- [x] Audit log (`audit.jsonl`, 0600): every mutating API/CLI action
  appended as JSONL (time, action, chat, result, detail)
- [x] Photo path restriction: only files under configured directories
  (default `~/workspace` and `/tmp`, `GRAMAGENT_PHOTO_DIRS`)
- [x] Session encryption at rest (opt-in): AES-256-GCM + scrypt via
  `GRAMAGENT_SESSION_PASSPHRASE`; a plaintext session migrates
  safely (loads as-is, encrypted on next store)
- [x] Threaded replies: `POST /send {"reply_to": <id>}`, CLI
  `send --reply-to <id>`; `/read` reports `reply_to` (verified live)
- [x] Join by invite link: `POST /join`, CLI `join <link|hash>`
  (verified live: joined «گزارش روزنه»)
- [x] Channel history read bug fixed: `messages.getHistory` on a
  channel returns `messages.channelMessages`, which the parser
  dropped — channel reads came back empty; also routes channel
  mark-as-read through `channels.readHistory` (verified live)
- [x] Tests: every package has at least one test file; `go test ./...`
  green (api, config, daemon, events, client, session, audit)
- [x] `go.mod` `go 1.26.0` (toolchain no longer downloads on go1.26.8);
  `ValidateAddr` fixed for IPv6 with `net.SplitHostPort`
- [x] App-credential env override (`GRAMAGENT_APP_ID` /
  `GRAMAGENT_APP_HASH`) verified by unit test and documented

Still open from this phase: acknowledgment of processed events by the
agent (cursor/ack beyond `?after=`), history synchronization for
missed messages, 2FA password change (SRP).

## Phase 3 — Agent integration

GramAgent speaks the agent's own language.

- [ ] MCP server (`telegram.search_messages`, `telegram.send_message`, …)
- [ ] MCP as the primary agent interface; HTTP API stays for general use
- [ ] CLI polish (scriptable, one static binary)
- [ ] Docs and examples for agents (Claude, OpenClaw, …)
- [ ] Agent skills: ready-made tool definitions for monitor / triage / reply / manage-channel jobs

## Phase 4 — Security & permissions

The daemon holds a full user session. Lock it down before it grows.

- [x] Scoped access: which chats the agent may read or send in
  (allowlist, Phase 2)
- [x] Audit log of everything the agent does (Phase 2)
- [x] Session encryption at rest (opt-in passphrase, Phase 2)
- [ ] Explicit confirmation for sensitive operations
- [ ] 2FA password change (SRP) — status read is done (Phase 1)

## Phase 5 — Advanced client features

The rest of the full client experience.

- [ ] Multi-account
- [ ] Channel and group management (create, settings, posting;
  join-by-invite is done in Phase 2)
- [ ] BotFather automation (create/manage bots via API — a bot was
  created manually via the daemon in Phase 1)
- [ ] Media download (upload is done)
- [ ] Message search, edit, delete, forward
- [ ] Event filters and webhooks
- [ ] Flood-wait-aware outbound queue

## Principles

- **Client, not wrapper.** Telegram Desktop, but the user is an agent:
  instant messages, full history, ordered chat list, unread counts,
  channels, bots.
- **Reliability is the moat.** Anyone can ship a wrapper; few maintain a
  client that runs for six months without losing an event or endangering
  a session.
- **Legitimate use only.** Rate limits, flood-wait handling, owner's
  consent. No spam, no bulk scraping, no AI training on Telegram data
  (API Terms §1.5).
- **Dedicated account.** Never test on a main Telegram account.
