<p align="center"><img src="brand/final/banner-readme.png" alt="AgentGram — The Telegram client for AI agents" width="100%"></p>

<p align="center">
  <img src="https://img.shields.io/badge/version-0.1.0--dev-00D1FF" alt="Version 0.1.0-dev">
  <img src="https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white" alt="Go 1.27+">
  <img src="https://img.shields.io/badge/MTProto-Layer%20236-2AABEE?logo=telegram&logoColor=white" alt="MTProto Layer 236">
  <img src="https://img.shields.io/badge/unofficial-third--party%20client-orange" alt="Unofficial">
  <img src="https://img.shields.io/badge/API-local%20HTTP%20%2B%20CLI-00D1FF" alt="Local API + CLI">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="License: MIT"></a>
  <a href="https://github.com/dalroot/gramagent/stargazers"><img src="https://img.shields.io/github/stars/dalroot/gramagent?style=flat" alt="GitHub Stars"></a>
  <a href="https://t.me/dallrep"><img src="https://img.shields.io/badge/Telegram-@dallrep-2CA5E0?logo=telegram&logoColor=white" alt="Telegram"></a>
</p>

<p align="center"><b>AgentGram</b> — a real Telegram user account, driven by your AI agent.<br>
<a href="https://dalroot.github.io/gramagent/">Website</a> · <a href="#-install">Install</a> · <a href="#-quickstart">Quickstart</a> · <a href="#-features">Features</a> · <a href="docs/API.md">API reference</a> · <a href="#-faq">FAQ</a> · <a href="https://t.me/dallrep">Telegram</a></p>

---

**AgentGram** is an independent, unofficial Telegram client built for AI
agents. It is a headless, always-on daemon that acts as a real Telegram
user account over MTProto — like Telegram Desktop, but with no UI and an
API made for agents instead of humans.

## ✨ Features

- One persistent MTProto connection (no login on every call)
- Real-time new-message events (push, not polling)
- Reads, sends and photos; reading a chat marks it as read, like a human opening it. Reads are complete: sender name/username, media details (kind, file, dimensions, poll options, webpage, ...), rich-message text flattened from blocks, entities, forwards, reactions, views and service actions
- History paging (`read --offset-id N`, API `GET /read?offset_id=N`) — one call returns at most the latest 100 messages, so the full history is reached page by page
- Official Telegram Desktop chat export (`export --chat X`, API `GET /export-chat`): `result.json` + `messages.html` with media, matching the Desktop layout and schema; the old JSON-array export is still available as `--format legacy` / `GET /export`
- Auto-read: every new incoming message is marked as read on arrival (toggle: `auto-read on|off`, API `GET/POST /auto-read`)
- Full account settings — profile, privacy, notifications, sessions, blocked users (read + write)
- Telegram Business, complete account-owner surface — opening hours, location, quick replies, greeting/away automations, intro, chat links, connected-bot automation (connect, rights, recipients, per-chat pause), folder tags, ads toggle, emoji status (read + write; see [docs/business-capabilities.md](docs/business-capabilities.md))
- Proxy support like Telegram Desktop: SOCKS5, HTTP, MTProto, plus `t.me/proxy` / `t.me/socks` link import
- Channels, groups and bots — create channels/groups, set photo, name,
  description and username, invite links and members, pin messages,
  promote/demote/restrict admins, hide the member list, archive chats;
  create bots by driving BotFather from the account itself
- Folders — create, add/remove chats, delete, suggested folders
- Account cleanup — audit joined channels, leave channels in bulk,
  clean deleted accounts and bots, delete history/messages
- Multiple accounts at once — one instance (own `tdata` folder, session
  and settings) per account, e.g. support, channel and personal
- **Bot connector: the agent's full control panel in Telegram** —
  connect an existing bot or create one via @BotFather (the agent
  proposes a name/username, you may suggest your own), with an
  approval card gating every setup step — connecting an
  existing bot sends a glass-button card from that same bot to the
  owner, and only the owner's click stores anything — and one-time
  pairing-code owner binding for a newly created bot. After setup the bot is not approval-only: two-way
  real-time chat and media (photo/video/voice/file both ways), a
  command menu (`/start` `/status` `/tasks` `/approvals` `/settings`
  `/help`) with glass buttons, tasks you pause/resume/cancel from the
  bot, approval cards edited in place after your click, result
  notifications, and in-bot settings (notifications, approval
  timeout, language). Owner-only: everyone else gets no reply and no
  event
- Local HTTP API on `127.0.0.1` only, Bearer-token authenticated
- CLI for one-shot commands (`whoami`, `chats`, `read`, `send`, `settings`, `proxy`, …)
- Written in Go with [gotd/td](https://github.com/gotd/td) (v0.170.0, MTProto Layer 236)

> AgentGram is not affiliated with Telegram. See
> [Telegram API Terms](#telegram-api-terms) below.

## 📌 Status

Working and **live-tested against real Telegram accounts**. Login,
daemon, read/send/photo/video, read-marks-read, full account settings,
proxy support, channel/group management, folders, cleanup tools and the
complete Telegram Business surface (36/36 official account-owner
capabilities) are implemented and verified live. Bots have been created
via BotFather driven through AgentGram itself.

Still future: MCP server (not built yet), event store with
cursor/acknowledgment, message search, 2FA password change (SRP).
See [ROADMAP.md](ROADMAP.md).

Website: **https://dalroot.github.io/gramagent/** — features, FAQ and a
ready-made install prompt for each agent (Muse, Claude, Codex, Gemini,
Copilot, Cursor and friends), in 11 languages including Persian.

## 🚀 Install

**Easiest: give it to your agent.** Copy this prompt to Muse or any
agent that can run shell commands — it clones, builds and connects
AgentGram; you only scan the login QR code:

```text
Set up AgentGram (github.com/dalroot/gramagent) on this machine and connect it to my Telegram account:

1. Clone the repo and build it:  go build -o gramagent ./cmd/gramagent
2. Start the daemon and show me the login QR code so I can scan it from Telegram → Settings → Devices.
3. After I confirm the scan, verify the session with the status command.
4. Then read my latest chats through the local API and summarize what needs my attention.

Rules: my account, my consent. Ask before sending any message. Respect rate limits.
```

Manual install requires Go 1.27+.

```sh
git clone https://github.com/dalroot/gramagent
cd gramagent
go build -o gramagent ./cmd/gramagent
```

Or install Go first (Linux amd64):

```sh
curl -sL https://go.dev/dl/go1.27.4.linux-amd64.tar.gz -o /tmp/go.tar.gz
tar -C ~/.local -xzf /tmp/go.tar.gz
export PATH=$HOME/.local/go/bin:$PATH
```

Note: `/tmp` on some systems is a small tmpfs — if a build runs out of
temp space, set `GOTMPDIR=$HOME/.cache/go-tmp`.

## ⚡ Quickstart

1. Log in once (phone code or QR). GramAgent ships with its own API
   credentials (registered for the GramAgent app), so no setup is
   needed — just like Telegram Desktop. This creates the session file
   in `tdata/session` next to the program (portable layout, like
   Telegram Desktop) — or `~/.config/gramagent/session` when no
   `tdata` folder exists — always `0600`:

```sh
./gramagent login --phone +1234567890
# or
./gramagent login --qr
```

   **Use a dedicated phone number for GramAgent. Never test on your
   main Telegram account.**

   To use your own API credentials instead, export them (or put them
   in `tdata/.env` / `~/.config/gramagent/.env`):

```sh
export GRAMAGENT_APP_ID=123456
export GRAMAGENT_APP_HASH=0123456789abcdef0123456789abcdef
```

2. Run the daemon:

```sh
./gramagent daemon
```

The local API listens on `127.0.0.1:8089`. The Bearer token is stored
in `tdata/.env` (portable) or `~/.config/gramagent/.env`
(`GRAMAGENT_API_TOKEN`, 0600).

3. Use it:

```sh
curl -H "Authorization: Bearer $(grep GRAMAGENT_API_TOKEN tdata/.env | cut -d= -f2)" \
  http://127.0.0.1:8089/whoami

./gramagent chats --limit 10
./gramagent read --chat @example --limit 5
./gramagent send --chat @example --text "hello from gramagent"
./gramagent send-photo --chat @example --file /tmp/photo.jpg --caption "hi"
./gramagent send-video --chat me --file /tmp/video.mp4 --caption "ep1"
./gramagent settings
./gramagent proxy show
./gramagent events --limit 10
```

One-shot commands (`whoami`, `chats`, `read`, `send`, `settings`,
`proxy`) print JSON on stdout and need no running daemon — they open
their own connection. `status` always exits 0 and reports the login
state in JSON.

## 🛠️ CLI reference

Every command prints JSON on stdout; errors go to stderr and exit
non-zero (except `status`, which always exits 0).

| Command | What it does |
|---|---|
| `version` | Print the version |
| `status` | Login/session state (JSON, always exits 0) |
| `login [--qr] [--phone +123...]` | Create a session interactively |
| `daemon` | Run the always-on daemon (API on 127.0.0.1:8089) |
| `bot-setup [--mode connect\|create] [--name N] [--username U] [--agent-name A] [--token-file F] [--owner-chat-id ID] [--chat @user]` | Connect an existing bot or create one via @BotFather; name/username proposed, your suggestion welcome, approval card gates every step; connect sends a glass-button approval card from the bot itself to the owner (`--owner-chat-id`, or `--chat` resolved to the owner); without an owner on create, a one-time pairing code binds the owner in the bot |
| `bot-status` | Connected bot state (never the token) |
| `bot-approve-request --title T [--details D] [--destination X] [--chat @user] [--wait S]` | Send an approval card and optionally wait for the decision |
| `bot-send --text "..."` | Message the owner through the bot |
| `bot-listen [--wait S] [--after ID]` | Long-poll owner events from the panel: chat, media, button clicks, task actions |
| `bot-reply --text "..." [--reply-to ID]` | Reply to the owner in the bot chat |
| `bot-typing` | Show "typing…" in the bot chat |
| `bot-media --file PATH [--caption "..."] [--kind K]` | Send photo/video/voice/file to the owner |
| `bot-task-add --title T [--status S] [--detail D]` | Register a task in the panel; owner can pause/resume/cancel it |
| `bot-task-list` | List panel tasks |
| `bot-notify --text "..." [--urgent] [--ack]` | Notify the owner (suppressed when notifications are off, unless urgent) |
| `whoami` | The logged-in account |
| `chats [--limit N]` | Recent dialogs, newest first |
| `read --chat X [--limit N] [--offset-id ID]` | Messages from a chat — and marks them as read (page backwards with `--offset-id`) |
| `export --chat X [--out dir] [--format json\|html\|both\|legacy] [--from DATE] [--to DATE] [--media LIST] [--no-media] [--size-limit MB] [--max N]` | Export a chat in the official Telegram Desktop format (`result.json` + `messages.html` + media); `--format legacy` writes the old JSON array |
| `download --chat X --message-id N [--out dir]` | Download a photo message to a file (`msg-<id>.jpg`, largest size) |
| `send --chat X --text "..." [--reply-to N]` | Send a text message (optionally as a threaded reply) |
| `send-photo --chat X --file /path/img.jpg [--caption "..."]` | Send a photo |
| `send-video --chat X --file /path/video.mp4 [--caption "..."]` | Send a video (duration/resolution read from the MP4 header) |
| `click --chat X --message-id N (--data-base64 B \| --data-text T)` | Press an inline callback button on a bot message |
| `join <t.me/+HASH or HASH>` | Join a private channel/group via its invite link |
| `allowlist [show]` / `allowlist add X` / `allowlist remove X` | Chat allowlist (empty = allow all) |
| `proxy show` | Current user proxy setting (secrets masked) |
| `proxy set --type socks5\|http\|mtproto --host H --port P [--user U --pass W] [--secret S]` | Set the user proxy (applies on next daemon start) |
| `proxy clear` | Remove the user proxy |
| `proxy test` | Verify the proxy reaches Telegram (full MTProto handshake) |
| `proxy import <link>` | Import from a `t.me/proxy`, `t.me/socks` or `tg://` link |
| `auto-read on\|off\|status` | Auto-read new messages (default on, no restart needed) |
| `settings` | Full account settings snapshot |
| `settings-profile [--first-name X] [--last-name Y] [--about Z]` | Update profile fields |
| `settings-username --username X` | Set username (empty removes it) |
| `settings-privacy --key K --rule everybody\|contacts\|nobody [--allow 1,2] [--deny 3,4]` | Set a privacy rule |
| `settings-notify [--chat X] [--show-previews true\|false] [--silent true\|false] [--mute-until N]` | Read or update notification settings |
| `settings-block --chat X` / `settings-unblock --chat X` | Block / unblock a peer |
| `settings-revoke --hash N` | Terminate a session |
| `settings-photo --file /path/img.jpg` | Set the profile photo |
| `settings-photo-delete` | Delete the current profile photo |
| `events [--limit N]` | Recent real-time events from `events.jsonl` |
| `business` | Telegram Business snapshot (hours, location, greeting, away, intro) |
| `business-timezones` | Timezones for opening hours |
| `business-hours --timezone ID --spec "mon 09:00-18:00,..."` / `--clear` | Set or remove opening hours |
| `business-location --address X [--lat N --long N]` / `--clear` | Set or remove the business location |
| `business-greeting --shortcut-id N [--no-activity-days N] [recipient flags]` / `--clear` | Greeting automation |
| `business-away --shortcut-id N --schedule always\|outside_work_hours\|custom [--start UNIX --end UNIX] [--offline-only]` / `--clear` | Away automation |
| `business-intro --title X --description Y [--sticker-id N --sticker-hash N]` / `--clear` | Business introduction |
| `business-links` | List business chat links |
| `business-link-create --message X [--title Y]` | Create a business chat link |
| `business-link-edit --slug S --message X [--title Y]` | Edit a business chat link |
| `business-link-delete --slug S` | Delete a business chat link |
| `business-link-resolve --slug S` | Open a business chat link |
| `business-bots` | List connected business bots |
| `business-bot-connect --bot @bot [--rights reply,read_messages\|all] [recipient flags]` | Connect a business bot / update its settings |
| `business-bot-disconnect --bot @bot` | Disconnect a business bot |
| `business-bot-pause --chat X [--resume]` | Pause or resume bot handling for a chat |
| `business-bot-disable-peer --chat X` | Disconnect a chat from business bots |
| `business-bot-confirm --bot @bot` | Confirm a bot connection request |
| `business-ads --enabled true\|false` | Sponsored-messages toggle |
| `business-folder-tags --enabled true\|false` | Folder tags toggle |
| `business-emoji-status --document-id N` / `--clear` | Custom emoji status |
| `quick-replies` | List quick-reply shortcuts |
| `quick-reply-messages --shortcut-id N` | Messages stored in a shortcut |
| `quick-reply-add (--shortcut NAME \| --shortcut-id N) --text "..."` | Add a text message to a shortcut |
| `quick-reply-send --chat X --shortcut-id N [--ids 1,2]` | Send a shortcut to a chat |
| `quick-reply-edit --shortcut-id N --id N --text "..."` | Edit a shortcut message |
| `quick-reply-delete-messages --shortcut-id N --ids 1,2` | Delete shortcut messages |
| `quick-reply-rename --shortcut-id N --name X` | Rename a shortcut |
| `quick-reply-reorder --order 1,2,3` | Reorder shortcuts |
| `quick-reply-delete --shortcut-id N` | Delete a shortcut |
| `quick-reply-check --name X` | Check a shortcut name |
| `create-channel` / `create-group` | Create a channel / group |
| `channel-photo` / `channel-about` / `channel-username` | Set channel photo, description, username |
| `invite-link` / `invite-to-channel` | Invite link / invite members |
| `pin` | Pin a message |
| `promote` / `demote` / `restrict-admin` / `admins` | Admin management |
| `hide-members` | Hide the member list from non-admins |
| `archive` | Move chats to the archive |
| `join` / `join-public` | Join by invite link / public username |
| `folders` / `folder-create` / `folder-add` / `folder-remove` / `folder-delete` | Folder management |
| `channels-audit` / `leave-channel` / `leave-channels` | Audit and leave channels |
| `cleanup-joins` / `cleanup-deleted` / `cleanup-bots` | Account cleanup |
| `delete-history` / `delete-messages` | Delete chat history / messages |
| `clean-old-photos` | Delete old profile photos |
| `create-sticker-pack` | Create a sticker pack |
| `click` | Press an inline bot button |

Telegram Business coverage is mapped against the official surface in
[docs/business-capabilities.md](docs/business-capabilities.md).
Everything except connected bots needs Telegram Premium on the
account (server-enforced).

A `--chat` value can be a username (with or without `@`), a phone
number, a `t.me/` link, or a numeric chat ID from the dialog list.

## 🌐 HTTP API reference

Base URL `http://127.0.0.1:8089`, every request needs
`Authorization: Bearer <token>`. All responses are JSON with an `ok`
field. Full reference: [docs/API.md](docs/API.md).

| Route | What it does |
|---|---|
| `GET /status` | Login state of the daemon's session |
| `GET /whoami` | The logged-in account |
| `GET /chats?limit=20` | Recent dialogs |
| `GET /read?chat=X&limit=20&offset_id=0` | Messages from a chat (marks them as read); `offset_id` pages backwards (0 = newest) |
| `GET /export?chat=X&max=0` | A chat's full history as one JSON payload, oldest first (`max` 0 = all) — the legacy array format |
| `GET /export-chat?chat=X&format=both&out=dir&from=DATE&to=DATE&media=LIST&size_limit_mb=N&max=0` | Export a chat in the official Telegram Desktop format (`result.json` + `messages.html` + media) into a directory on the daemon host |
| `GET /download?chat=X&message_id=N&out=dir` | Download a photo message to a file on the daemon host (largest size) |
| `POST /send` | Send a text message (optional `reply_to` for threaded replies) |
| `POST /send-photo` | Send a photo from a local file |
| `POST /send-video` | Send a video from a local file |
| `POST /click` | Press an inline callback button on a bot message |
| `POST /join` | Join a private channel/group via invite link or hash |
| `GET /allowlist` / `POST /allowlist/add` / `POST /allowlist/remove` | Chat allowlist (empty = allow all) |
| `GET /proxy` / `POST /proxy` | Show / set the user proxy (secrets masked) |
| `POST /proxy/clear` | Remove the user proxy |
| `POST /proxy/test` | Verify the proxy reaches Telegram |
| `POST /proxy/import` | Import a proxy from a share link |
| `GET /auto-read` / `POST /auto-read` | Show / set the auto-read flag (default on, applies immediately) |
| `GET /settings` | Full account settings snapshot |
| `POST /settings/profile` | Update profile fields |
| `POST /settings/username` | Set username |
| `POST /settings/privacy` | Set a privacy rule |
| `POST /settings/notify` | Read or update notification settings |
| `POST /settings/block` / `POST /settings/unblock` | Block / unblock a peer |
| `POST /settings/revoke-session` | Terminate a session by hash |
| `POST /settings/photo` / `POST /settings/photo-delete` | Set / delete the profile photo |
| `GET /events?limit=50` | Recent real-time events (stable IDs, `?after=<id>` cursor) |
| `POST /bot/setup` | Connect/create the bot, gated by the user's approval card |
| `GET /bot/status` | Connected bot state (never the token) |
| `POST /bot/approvals` / `GET /bot/approvals/:id?wait=S` | Approval card (glass buttons in the bot; reply card only before a bot exists) + long-poll decision |
| `POST /bot/send` | Message the owner through the bot |
| `GET /bot/messages?wait=S&after=ID` | Long-poll owner panel events (chat, media, callbacks, task actions) |
| `POST /bot/reply` / `POST /bot/typing` / `POST /bot/edit` | Chat reply, typing action, edit an agent message |
| `POST /bot/media` | Send local media to the owner (allowed directories only) |
| `GET/POST /bot/tasks`, `POST /bot/tasks/update` | Panel tasks the owner controls with glass buttons |
| `POST /bot/notify` | Result/news notification with optional buttons |
| `GET/POST /bot/settings` | Panel settings: notifications, approval timeout, language |
| `GET /bot/approvals` | Pending approval cards |

## ⚙️ Configuration

| Variable | Default | Description |
|---|---|---|
| `GRAMAGENT_APP_ID` | built-in | Telegram `api_id` (override to use your own app) |
| `GRAMAGENT_APP_HASH` | built-in | Telegram `api_hash` (override to use your own app) |
| `GRAMAGENT_SESSION` | `tdata/session` or `~/.config/gramagent/session` | Session file |
| `GRAMAGENT_API_ADDR` | `127.0.0.1:8089` | Local API address (loopback only) |
| `GRAMAGENT_API_TOKEN` | generated | Local API Bearer token |
| `GRAMAGENT_CONFIG_DIR` | `tdata/` if portable, else `~/.config/gramagent` | Session + `.env` + `proxy.json` |
| `GRAMAGENT_DATA_DIR` | `tdata/` if portable, else `~/.local/share/gramagent` | `events.jsonl` |
| `GRAMAGENT_PROXY` | — | Egress proxy URL (`http://…`, HTTP CONNECT) |
| `GRAMAGENT_SESSION_PASSPHRASE` | — | Encrypts the session file at rest (AES-256-GCM, scrypt); empty = plaintext `0600` file as before |
| `GRAMAGENT_BOT_TOKEN` | — | Existing bot token for `bot-setup --mode connect` (or use `--token-file`; stored 0600, never printed) |
| `GRAMAGENT_PHOTO_DIRS` | `~/workspace,/tmp` | Comma-separated directories media files must live under (`/send-photo`, `/send-video`, profile photo) |
| `GRAMAGENT_PROXY_TYPE` / `_HOST` / `_PORT` / `_USER` / `_PASS` / `_SECRET` | — | Override the user proxy from the environment |

Credentials are read from the environment first, then from `.env`.
They are never logged and never appear in API responses.

## 🔀 Proxy

The client dials Telegram through the proxy from the environment
(`GRAMAGENT_PROXY`, then `ALL_PROXY` / `HTTP_PROXY`) via HTTP CONNECT,
falling back to a direct connection when no proxy is set. Some networks
only allow proxied egress, where a direct MTProto dial is dropped.

On top of that, a user proxy can be set like in Telegram Desktop
(`proxy show/set/clear/test/import`, or `GET/POST /proxy`): SOCKS5,
HTTP, or MTProto (secret as hex — simple, `dd`-secured or `ee`-TLS).
It is stored in `proxy.json` (0600) in the config directory and
applies on the next daemon start; one-shot commands pick it up
immediately. `proxy test` builds a throwaway client and performs the
full MTProto handshake through the proxy chain — it never logs in and
never touches the daemon's session. Secrets are never shown in outputs.
Telegram Desktop's separate "proxy for calls" does not apply here —
GramAgent has no voice calls.

## 💾 Portable layout

When a `tdata/` directory exists next to the executable, **all** state
lives there — session, `.env` (API token), `proxy.json`, `events.jsonl`
— like Telegram Desktop portable. The whole folder can be moved or
copied as one unit. Otherwise state splits between
`~/.config/gramagent` (session, `.env`, `proxy.json`) and
`~/.local/share/gramagent` (`events.jsonl`).

## 🛡️ Privacy & Security

- The API binds loopback only (non-loopback addresses are refused).
- API token, session file and `proxy.json` are all `0600`; config and
  data directories are `0700`.
- Chat allowlist (`allowlist.json`, `0600`): when non-empty, only the
  listed chats may be read from or sent to — enforced on `/read`,
  `/send`, `/send-photo`, `/send-video`, `/click` and the `/settings/block` and `/settings/unblock`
  writes, in the API and the CLI. Empty means allow all.
- Audit log (`audit.jsonl`, `0600`): every mutating API/CLI action is
  appended as one JSON line (time, action, chat, result). Auto-read
  itself is not audited — it would flood the log.
- Photo path restriction: `/send-photo`, `/send-video` and profile photos only accept
  absolute paths under `GRAMAGENT_PHOTO_DIRS` (default `~/workspace`
  and `/tmp`); traversal out is rejected.
- Session encryption at rest (opt-in): with
  `GRAMAGENT_SESSION_PASSPHRASE` set, the session file is encrypted
  with AES-256-GCM (scrypt key derivation). A plaintext session made
  before enabling it keeps working and is encrypted on the next store;
  losing the passphrase makes the session unreadable — keep it safe.
- `tdata/`, `.env`, session files and `events.jsonl` are gitignored
  and must never be committed — the repo carries no credentials.
- Proxy passwords and MTProto secrets are stored only in `proxy.json`
  (0600) and are never printed in CLI/API output, logs, or error
  messages — outputs carry only `has_password` / `has_secret` flags.
- The daemon only acts on the account owner's behalf, with their
  knowledge and consent.

## 🧱 Layout

```
cmd/gramagent/        CLI entrypoint (login, daemon, status, whoami, chats, read, send, events, settings, proxy)
internal/audit/       append-only audit log (audit.jsonl, 0600)
internal/config/      env + .env config, token generation (0600), proxy setting (proxy.json, 0600), auto-read flag, chat allowlist
internal/session/     MTProto session file storage (0600), optional AES-256-GCM encryption at rest
internal/client/      gotd wrapper: status, dialogs, history (marks read), send, threaded replies, send-photo, send-video, inline-button click, join via invite, settings, proxy dialers + link parser
internal/auth/        phone-code login, QR login
internal/api/         local HTTP API (127.0.0.1 only, Bearer token)
internal/events/      real-time event sink (events.jsonl + ring buffer, stable IDs, dedup, cursor, survives restarts)
internal/daemon/      always-on wiring: client + updates + API
docs/                 ARCHITECTURE.md, API.md
```

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md),
[docs/API.md](docs/API.md) and the full plan in [PLAN.md](PLAN.md).
The pitch is in [PROPOSAL.md](PROPOSAL.md); what is next is in
[ROADMAP.md](ROADMAP.md).

## 📜 Telegram API Terms

GramAgent is a third-party client built on the Telegram API (MTProto).
Telegram's [API Terms of Service](https://core.telegram.org/api/terms)
explicitly welcome developers to build Telegram-like apps free of
charge, with conditions. GramAgent is designed to comply:

- **Its own `api_id`.** GramAgent ships with API credentials
  registered for the GramAgent app itself at my.telegram.org — like
  Telegram Desktop ships with its own. Users may override them with
  their own app's credentials.
- **Unofficial.** GramAgent is presented as an unofficial client. It
  does not use the word "Telegram" in its name and does not use the
  official Telegram logo.
- **No spam, no flood.** The daemon sends with human-like pacing and
  respects Telegram's flood-wait limits. Mass messaging, bulk adds and
  anything spam-like are out of scope and will get the account banned.
- **Consent.** It only acts on the account owner's behalf, with their
  knowledge and consent.
- **No AI training on Telegram data.** Data obtained from Telegram must
  not be used to train or fine-tune AI/ML models (API Terms §1.5).
  GramAgent itself is a client, not a training pipeline.

Accounts using unofficial clients are subject to Telegram's abuse
monitoring. Misuse can lead to a permanent ban. Use a dedicated
account, behave like a human, and don't automate anything you wouldn't
do by hand.

## ❓ FAQ

**Is AgentGram official?** No. It is an unofficial, open-source client
that connects through Telegram's public MTProto protocol, like other
third-party clients, and follows Telegram's API terms — including user
consent and no training on your data.

**Is this a bot?** No. Bots are limited accounts with a BotFather token.
AgentGram logs in as a real user account — yours — so your agent can do
everything you can do in Telegram: join groups, read history, manage
channels, change your username, photo and bio.

**Will my account get banned?** AgentGram is built to behave: it spaces
writes, honors FLOOD_WAIT, and never retries through peer-flood limits.
Abuse gets accounts limited on any client; respectful, consented use is
the design center here.

**Which agents can use it?** Any agent that can run shell commands or
call a local HTTP API — Muse, Claude, Codex, Gemini, Copilot, Cursor
and friends. Ready-made install prompts are on the
[website](https://dalroot.github.io/gramagent/).

**Where does my data live?** On your machine. Sessions and caches are
local files you control; the API binds to localhost with a token.
Nothing is sent to us — there is no "us" server.

**Can I connect several accounts?** Yes — run one instance per account,
each with its own `tdata` folder, session and settings.

**Do Business features need Premium?** Most do, because Telegram itself
gates them behind Premium; connected-bot automation works without it.
AgentGram implements all 36 capabilities so they are ready the moment
you have Premium.

## 🤝 Contributing

Issues and pull requests are welcome. Before opening a PR:

1. Run `go build ./...`, `go vet ./...` and `go test ./...` — all green.
2. Never commit sessions, `.env` files, exports, logs or `tdata/` —
   they are gitignored for a reason.
3. Describe what changed, why, and how you verified it; note anything
   you could not verify live against Telegram.

## 🗺️ Roadmap

Next up: MCP server (not built yet), event store with
cursor/acknowledgment, message search, 2FA password change (SRP) and
prebuilt binaries. See [ROADMAP.md](ROADMAP.md).

## 📜 License

MIT — see [LICENSE](LICENSE).

## 🌐 Community & Support

- 📢 **Telegram channel:** [t.me/dallrep](https://t.me/dallrep) — releases and news
- 💬 **Telegram group:** [WILDLANDS](https://t.me/+vZCxsX6uOM4xMzA8) — questions and support
- 🌍 **Website:** [dalroot.github.io/gramagent](https://dalroot.github.io/gramagent/) — features, FAQ and install prompts in 11 languages
- 🐛 **Issues:** [github.com/dalroot/gramagent/issues](https://github.com/dalroot/gramagent/issues)
