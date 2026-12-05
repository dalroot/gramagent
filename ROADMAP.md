# GramAgent — Roadmap

The plan for turning GramAgent from an MVP into the full Telegram client
for AI agents. Status as of 2026-12-04.

## Phase 1 — Full client (MVP) — Done

The core client: a stable, always-on MTProto connection with the essential
operations an agent needs.

- [x] Phone-code and QR login, persistent session (`0600`)
- [x] Always-on daemon with graceful shutdown
- [x] `status`, `whoami`, list chats, read, send (CLI + HTTP API)
- [x] Real-time new-message events (JSONL sink + ring buffer)
- [x] Local HTTP API on `127.0.0.1:8089`, Bearer-token auth
- [x] README, architecture + API docs, MIT license, systemd unit
- [x] `go build`, `go vet`, `gofmt` clean

Not yet done in this phase: live testing against a real Telegram account
(requires the owner's own `api_id`/`api_hash` and a dedicated number).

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
- [ ] Session revoke

## Phase 5 — Advanced client features

The rest of the full client experience.

- [ ] Multi-account
- [ ] Channel and group management (create, settings, posting)
- [ ] BotFather workflows (create bots, manage them)
- [ ] Media upload and download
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
