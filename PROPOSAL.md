# GramAgent — Proposal

**One line:** An unofficial Telegram client built for AI agents, not humans.

**Pitch:** Telegram Desktop — but the user is an agent.

---

## 1. The problem

AI agents increasingly need to *live inside Telegram* — not as bots, but as a user:
read chats, reply to people, manage channels, create bots, act on messages the
moment they arrive.

Today's options are all wrong for that job:

| Option | Why it fails agents |
|---|---|
| **Bot API** | Can't act as a user. Can't read arbitrary chats, can't manage channels as a user, can't do anything a bot isn't allowed to do. |
| **Telethon / Python scripts** | One-shot. Every call logs in again, no persistent connection, no push events, no daemon. Fine for a script, useless as infrastructure. |
| **TDLib** | A general-purpose library, not an agent-ready service. Heavy, C++, built for apps. |
| **Telegram Desktop / Web** | GUI for humans. An agent can't click. |

There is no tool that gives an AI agent the full Telegram client experience.

## 2. The idea — what "client" means

GramAgent is a **client**, not a wrapper. Unofficial Telegram clients are
already almost identical to official Telegram — that is the point.

When a human opens Telegram on Android or Desktop, they get the whole
experience: new messages instantly, full read history, the chat list ordered
by recency with unread counts, channels, bots, everything. GramAgent gives an
agent **exactly that** — the complete client experience, consumed through an
API instead of a screen.

The added value on top of the full client:

- **MCP server** — the agent talks to Telegram in its own native language
  (`telegram.search_messages`, `telegram.send_message`, ...), pluggable into
  Claude, OpenClaw, and other agent runtimes.
- **CLI** — scriptable, headless, one static binary.
- **Agent skills** — ready-made tool definitions and workflows for common
  agent jobs (monitor chats, triage, reply, manage a channel).
- **Reliable events** — an event store with a stable cursor and
  acknowledgment, so no message is lost when the agent restarts and none is
  processed twice.

Design philosophy: **software made for agents, not humans** — the same idea
behind CLI-first tools like `x-use` (an X/Twitter CLI built for an agent to
post, not for a human to browse). GramAgent applies that pattern to Telegram.

## 3. Who it's for

1. **AI-agent builders** who need their agent to operate a Telegram account.
2. **Automation developers** who run Telegram as infrastructure (channels, support, monitoring).
3. **Agent-framework authors** who want a Telegram "body" they can plug their agent's brain into.

Explicitly **not** for: spam, mass scraping, fake engagement, or training AI
models on Telegram data (Telegram API Terms §1.5 forbids the last one).

## 4. Architecture (MVP)

- **Language:** Go + `gotd/td` (most mature non-Python MTProto library; single static binary, easy cross-compile, contributor-friendly).
- **Layout:** `cmd/gramagent` + `internal/{config, session, client, auth, api, events, daemon}` — modular, clean, extensible.
- **Session:** one MTProto session file, `0600`, long-lived like Telegram Desktop's. (Long-lived is not guaranteed forever — sessions can be revoked; the client must handle re-login gracefully.)
- **API:** HTTP on `127.0.0.1:8089`, Bearer token auth. Endpoints: `/status`, `/whoami`, `/chats`, `/read`, `/send`, `/send-photo`, `/proxy` (+ `/clear`, `/test`, `/import`), `/settings` (+ `/profile`, `/username`, `/privacy`, `/notify`, `/block`, `/unblock`, `/revoke-session`, `/photo`, `/photo-delete`), `/events`.
- **Events:** append-only JSONL queue today; an event store with cursor + acknowledgment is the next step (see §6).
- **Auth:** phone-code and QR login, implemented but only ever run by the account owner.
- **Proxy:** environment egress proxy (HTTP CONNECT) plus a user proxy setting — SOCKS5, HTTP, MTProto — with `t.me/proxy` / `t.me/socks` link import and a full-handshake connectivity test.

## 5. MVP scope — built and live-tested (2026-12-05)

1. Login (phone code + QR) and persistent session
2. Daemon with always-on connection
3. `status`, `whoami`, list chats
4. Read and send messages — reading marks them as read, like a human client
5. Photo sending
6. Full account settings, read + write (profile, username, privacy, notifications, sessions, blocked users, profile photo; 2FA status read-only)
7. Proxy support: SOCKS5, HTTP, MTProto + share-link import + connectivity test
8. Real-time event stream
9. README + architecture docs + MIT license

Verified live against a real Telegram account (dedicated number):
login, daemon, chats/read/send/photo, read-marks-read (unread 5 → 0),
settings snapshot + a write test (bio set and restored), proxy
round-trip + dead-proxy dial proof + reconnect after clearing. A bot
(GramAgent, @GramAgentClientBot) was created via BotFather from the
account.

Known gaps, accepted as next work — not as a rebrand:

- Event reliability: no cursor/acknowledgment/dedup yet.
- No MCP server yet.
- No permission scopes, audit log, or session encryption at rest yet.
- 2FA password change (SRP) not implemented; status read only.

## 6. Roadmap

- **Phase 1 — Full client (done, MVP, live-tested):** stable connection, auth, read/send/photo, read receipts, full settings, proxy support, real-time events.
- **Phase 2 — Reliable events:** event store, cursor, acknowledgment, dedup, recovery after restart.
- **Phase 3 — Agent integration:** MCP server, HTTP API, CLI, docs and examples for agents.
- **Phase 4 — Security & permissions:** scoped access (which chats the agent may read/send in), audit logs, session encryption, explicit confirmation for sensitive operations, 2FA password change (SRP).
- **Phase 5 — Advanced client features:** multi-account, channel/group management, BotFather automation (create/manage bots via API), media download, message search/edit/delete/forward, event filters and webhooks, flood-wait-aware outbound queue.

## 7. Risks and honest limits

- **Ban risk is real.** Telegram watches unofficial clients. Spam, flood, mass joins, and bulk scraping get accounts banned. GramAgent must behave like a careful human, with rate limits and flood-wait handling — and it must never be used on a main account. (Recommended: a dedicated number/account.) Warm-up is not a way around anti-abuse limits; the product is designed around legitimate use, rate limits, and the account owner's consent.
- **ToS.** Third-party clients are explicitly allowed by Telegram's API Terms, but with conditions: its own `api_id` (GramAgent ships with one registered for the app), no "Telegram" in the name without "Unofficial", no official logo, no actions on behalf of users without consent, no AI training on Telegram data.
- **Thin moat.** A developer can combine Telethon + a daemon + a queue and build much of this. The defense is not the connection — it is reliability, the full client experience, MCP, permissions, and packaging. Anyone can ship a wrapper; few will maintain a client that runs for six months without losing an event or endangering a session.
- **gotd maturity.** gotd is the best Go option, but reconnect, update synchronization, and session recovery will eat real development time.
- **Trust.** The daemon holds a full user session. Session storage and the local API token must be locked down (localhost-only, token auth, `0600` files) — encryption and scopes come in Phase 4.

## 8. Questions for discussion

1. Is "Telegram Desktop, but the user is an agent" a clear enough pitch — or does it still need one sentence more?
2. What belongs in the agent's toolset first — which `telegram.*` tools would an agent actually call every day?
3. MCP scope: a thin MCP layer over the HTTP API, or MCP as the primary interface?
4. How do you keep an unofficial client account safe in practice (limits, behavior, dedicated number)?
5. Open source + sustainability: MIT and free forever, or is there a hosted/Pro version that doesn't betray the idea?
6. What is the single most likely reason this project fails — and how do we design against it from day one?
7. Which market, in the end: (A) open-source tool for developers building agents, (B) infrastructure teams use to connect their agents to Telegram, or (C) a public Telegram runtime any agent (Claude, GPT, OpenClaw, ...) can use?

---

*Project: GramAgent — by Tavana Mohammadi (dalroot). Status: MVP built (Go, gotd/td) and live-tested on a dedicated account, 2026-12-05.*
