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

## Phase 2 — Reliable events — Next

No message lost, none processed twice — even across restarts.

- [ ] Event store with a stable, persistent cursor
- [ ] Acknowledgment: the agent confirms what it processed
- [ ] Deduplication on redelivery
- [ ] Recovery: resume from the last acknowledged cursor after restart
- [ ] History synchronization for missed messages

## Phase 3 — Agent integration

GramAgent speaks the agent's own language.

- [ ] MCP server (`telegram.search_messages`, `telegram.send_message`, …)
- [ ] MCP as the primary agent interface; HTTP API stays for general use
- [ ] CLI polish (scriptable, one static binary)
- [ ] Docs and examples for agents (Claude, OpenClaw, …)
- [ ] Agent skills: ready-made tool definitions for monitor / triage / reply / manage-channel jobs

## Phase 4 — Security & permissions

The daemon holds a full user session. Lock it down before it grows.

- [ ] Scoped access: which chats the agent may read or send in
- [ ] Audit log of everything the agent does
- [ ] Session encryption at rest
- [ ] Explicit confirmation for sensitive operations
- [ ] 2FA password change (SRP) — status read is done (Phase 1)

## Phase 5 — Advanced client features

The rest of the full client experience.

- [ ] Multi-account
- [ ] Channel and group management (create, settings, posting)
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
