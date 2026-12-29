# GramAgent local API

Base URL: `http://127.0.0.1:8089` (loopback only).

Every request requires:

```
Authorization: Bearer <token>
```

The token is stored in `~/.config/gramagent/.env` as
`GRAMAGENT_API_TOKEN`. All responses are JSON with an `ok` field:

```json
{"ok": true, ...}
{"ok": false, "error": {"code": "unauthorized", "message": "..."}}
```

## `GET /status`

Login state of the daemon's session.

```json
{
  "ok": true,
  "logged_in": true,
  "user": {"id": 123456789, "first_name": "Gram", "username": "gramagent"}
}
```

If the session is not authorized: `{"ok": true, "logged_in": false}`.

## `GET /whoami`

The logged-in account. `503 not_logged_in` when unauthorized.

```json
{
  "ok": true,
  "user": {
    "id": 123456789,
    "first_name": "Gram",
    "last_name": "",
    "username": "gramagent",
    "phone": "+1234567890",
    "bot": false
  }
}
```

## `GET /chats?limit=20`

Recent dialogs, newest first.

```json
{
  "ok": true,
  "chats": [
    {
      "id": 987654321,
      "type": "channel",
      "title": "Reports",
      "username": "reports",
      "unread": 3,
      "last_message_id": 42,
      "last_message_text": "hello",
      "last_message_date": 1764800000
    }
  ]
}
```

`type` is one of `user`, `bot`, `chat`, `channel`.

## `GET /read?chat=<name>&limit=20&offset_id=0`

Messages from a chat. `chat` is a username (with or without `@`), a
phone number (`+...`), a `t.me/` link, or a numeric chat ID from the
dialog list.

One call returns at most the latest 100 messages. `offset_id` pages
backwards: pass the oldest message ID seen so far to fetch the next
older page (`0` means the newest messages).

Reading a chat marks its messages as read, exactly like opening it
in a Telegram client — the sender sees them as seen.

Each message is complete, not text-only: sender name and username
(`from_name`, `from_username`), media details (`media`: kind, file
name, mime type, size, dimensions, duration, photo sizes, poll
options, webpage fields, contact/geo fields, ...), rich-message
text flattened from its blocks (`rich`, also mirrored into `text`
when the plain field is empty — bots that send rich messages carry
their words there), entities, forward origin, reactions, views,
forwards, edit date, pin/silent flags, and service messages with
their `action` (pin, join, title change, ...) instead of dropping
them.

```json
{
  "ok": true,
  "messages": [
    {
      "id": 42,
      "date": 1764800000,
      "text": "hello",
      "out": false,
      "from_id": 111222333,
      "chat_id": 987654321
    }
  ]
}
```

## `GET /export?chat=<name>&max=0`

A chat's full history as one JSON payload, oldest first. It pages
through the history with `offset_id` until no messages remain
(`max` 0 means no limit). Reading a chat marks its messages as read,
like `GET /read`.

```json
{
  "ok": true,
  "chat": "4382000216",
  "count": 808,
  "messages": [
    {
      "id": 2,
      "date": 1764300000,
      "text": "...",
      "out": false,
      "from_id": 111222333,
      "chat_id": 4382000216
    }
  ]
}
```

The CLI equivalent writes the same history to a file:
`export --chat X --format legacy [--out file.json] [--max N]` (file
written 0600; default name `export-<chat>-<date>.json`).

## `GET /export-chat?chat=<name>&format=both&out=<dir>`

Export one chat in the official Telegram Desktop format: `result.json`
(a single Chat object with the official message schema) and/or
`messages.html` (paginated, 1000 messages per file), with media in the
official subfolders (`photos/`, `video_files/`, `round_video_messages/`,
`animations/`, `stickers/`, `voice_messages/`, `files/`, `contacts/`).
Media files use the official names (`photo_1@DD-MM-YYYY_hh-mm-ss.jpg`,
`video_1@...mp4`, `audio_1@...ogg`, `sticker.webp`, `AnimatedSticker.tgs`)
and thumbnails (`photo_1@..._thumb.jpg`, `video_1@...mp4_thumb.jpg`).
A file skipped by the media-type filter or the size limit is replaced
by the official warning string in `result.json` (and in the HTML).
A public group/channel export contains only your own messages, like
the Desktop export. The HTML uses the official DOM structure (joined
messages, date dividers, nested forwarded blocks, reply links).

Query parameters:

- `format`: `json`, `html` or `both` (default `both`)
- `out`: output directory (default `export-<chat>-<date>`)
- `from`, `to`: date range, `YYYY-MM-DD` or RFC3339
- `media`: comma-separated types to include —
  `photos,videos,voice,round,stickers,gifs,files` (default: all)
- `no_media=true`: skip all media
- `size_limit_mb`: max MB per file (0 = unlimited)
- `max`: max messages (0 = all)

```json
{
  "ok": true,
  "chat": "J4MASB",
  "chat_type": "personal_chat",
  "format": "both",
  "message_count": 42,
  "media_files": 2,
  "media_skipped": 0,
  "dir": "export-J4MASB-20261207-123456",
  "result_json": "export-J4MASB-20261207-123456/result.json",
  "messages_html": "export-J4MASB-20261207-123456/messages.html"
}
```

The CLI equivalent: `export --chat X [--out dir] [--format json|html|both] [--from DATE] [--to DATE] [--media LIST] [--no-media] [--size-limit MB] [--max N]`.

## `GET /download?chat=<name>&message_id=<N>&out=<dir>`

Download a photo message into a directory on the daemon host and
return where it landed. The largest size of the photo is downloaded
(Telegram serves photos as sized thumbnails; the largest size is the
full rendition for screenshots and phone photos). A fresh file
reference is fetched with the message, and an expired reference is
refreshed by re-fetching the message. The file is written 0600 as
`msg-<id>.<ext>` (`out` defaults to `.`).

```json
{
  "ok": true,
  "chat": "8629398713",
  "message_id": 40,
  "path": "/tmp/msg-40.jpg",
  "width": 697,
  "height": 405,
  "bytes": 33491,
  "size_type": "x"
}
```

The CLI equivalent: `download --chat X --message-id N [--out dir]`.

## `POST /send`

Send a text message. Body:

```json
{"chat": "@example", "text": "hello from gramagent"}
```

Optional `reply_to` sends it as a threaded reply to that message ID:

```json
{"chat": "@example", "text": "replying", "reply_to": 42}
```

Response:

```json
{"ok": true, "message_id": 43}
```

`message_id` is 0 if Telegram did not report one.

## `POST /send-photo`

Upload a local image file and send it as a photo. Body:

```json
{"chat": "@example", "file": "/abs/path.jpg", "caption": "hello"}
```

`file` is a path the daemon can read on this machine. Only absolute
paths under the configured photo directories are accepted (default
`~/workspace` and `/tmp`, see `GRAMAGENT_PHOTO_DIRS`); anything
outside them, including traversal (`..`), is rejected. Response:

```json
{"ok": true, "message_id": 43}
```

`message_id` is 0 if Telegram did not report one.

## `POST /send-video`

Upload a local video file and send it as a video message. Body:

```json
{"chat": "@example", "file": "/abs/path.mp4", "caption": "hello"}
```

`file` is a path the daemon can read on this machine. Only absolute
paths under the configured photo directories are accepted (default
`~/workspace` and `/tmp`, see `GRAMAGENT_PHOTO_DIRS`); anything
outside them, including traversal (`..`), is rejected. Duration and
resolution are read from the MP4 header when possible and sent as
video attributes (streaming enabled); files that are not MP4, or
whose header cannot be read, are still sent without attributes.
Videos up to 2 GiB are accepted. The request timeout is 10 minutes,
so a large upload on a slow link has room to finish. `chat` may be
`me` for Saved Messages. Response:

```json
{"ok": true, "message_id": 43}
```

`message_id` is 0 if Telegram did not report one.

## `POST /join`

Join a private channel or group via its invite link or hash. Body
(`link` or `hash`, either one):

```json
{"link": "https://t.me/+9FphHMc-aiAzNGRh"}
```

Response:

```json
{"ok": true, "chat_id": 4382000216, "title": "گزارش روزنه"}
```

If the account is already a member, it returns the chat without
joining again.

## `POST /click`

Press an inline callback button on a bot message. Body (`chat`,
`message_id`, and one of `data_base64` / `data_text` — the data as
carried by a button in a `/read` or `/export` response):

```json
{"chat": "@examplebot", "message_id": 473, "data_base64": "Bg8AHRs..."}
```

Response:

```json
{"ok": true, "chat": "@examplebot", "message_id": 473,
 "answer": {"alert": false, "cache_time": 1, "native_ui": true}}
```

`answer` is the bot's callback answer: an optional toast/alert
`message` and an optional `url`. The bot's follow-up, if any, arrives
as a new or edited message — read the chat again to see it.

## `GET /settings`

The full account snapshot: profile, privacy rules, notification
settings, sessions, blocked users and two-factor status.

```json
{
  "ok": true,
  "settings": {
    "profile": {"id": 123456789, "first_name": "Gram", "username": "gramagent", "phone": "+1234567890", "about": "hello"},
    "privacy": {
      "last_seen": {"rule": "contacts"},
      "phone_number": {"rule": "everybody", "deny": [111222333]}
    },
    "notify": {"show_previews": true, "silent": false, "mute_until": 0},
    "notify_categories": {
      "users": {"show_previews": true},
      "chats": {"show_previews": true},
      "broadcasts": {"show_previews": true}
    },
    "sessions": [
      {"hash": 123456789, "device_model": "GramAgent", "platform": "Linux", "app_name": "GramAgent", "country": "US", "ip": "1.2.3.4", "current": true, "date_active": 1764800000, "date_created": 1764700000}
    ],
    "blocked": [{"id": 111222333, "name": "Spammer", "username": "spammer"}],
    "two_factor": {"has_password": false, "has_recovery": false, "has_secure_values": false, "hint": ""}
  }
}
```

Privacy keys: `last_seen`, `profile_photo`, `phone_number`,
`phone_calls`, `phone_p2p`, `forwards`, `chat_invite`,
`added_by_phone`, `voice_messages`, `about`, `birthday`,
`star_gifts_auto_save`. A privacy `rule` is `everybody`, `contacts`,
`nobody` or `custom`; `allow`/`deny` are user IDs.

## `POST /settings/profile`

Update profile fields. Only the fields present are changed.

```json
{"first_name": "Gram", "last_name": "", "about": "hello"}
```

Response: `{"ok": true, "profile": {...}}`.

## `POST /settings/username`

Set the account username. An empty username removes it.

```json
{"username": "gramagent"}
```

Response: `{"ok": true, "profile": {...}}`.

## `POST /settings/privacy`

Set one privacy key's rule. `rule` is `everybody`, `contacts` or
`nobody`; `allow`/`deny` are user IDs to explicitly allow or deny on
top of the base rule.

```json
{"key": "last_seen", "rule": "contacts", "allow": [111222333], "deny": []}
```

Response: `{"ok": true, "key": "last_seen", "privacy": {"rule": "contacts", "allow": [111222333]}}`.

## `POST /settings/notify`

Read or update notification settings. `peer` is empty for the global
(users) default, or a username / phone / numeric chat ID. With no
value fields it only returns the current settings. `show_previews`
and `silent` are optional (absent means "Telegram default");
`mute_until` is a unix time, 0 unmutes.

```json
{"peer": "", "show_previews": true, "silent": false, "mute_until": 0}
```

Response: `{"ok": true, "peer": "", "notify": {"show_previews": true, "silent": false}}`.
`mute_until` is a unix time; 0 unmutes.

## `POST /settings/block` / `POST /settings/unblock`

Block or unblock a peer.

```json
{"chat": "@example"}
```

Response: `{"ok": true, "blocked": true, "chat": "@example"}`.

## `POST /settings/revoke-session`

Terminate one session by hash (from `GET /settings`). The current
session cannot be revoked.

```json
{"hash": 123456789}
```

Response: `{"ok": true, "revoked": true, "hash": 123456789}`.

## `POST /settings/photo` / `POST /settings/photo-delete`

Set the profile photo from a local file the daemon can read, or
delete the current profile photo.

```json
{"file": "/abs/path.jpg"}
```

Response: `{"ok": true, "photo_id": 987654321}`.

## Telegram Business

Full capability matrix: [business-capabilities.md](business-capabilities.md).
Everything except connected bots requires Telegram Premium
(server-enforced). Recipient objects look like
`{"existing_chats": true, "new_chats": true, "contacts": true,
"non_contacts": true, "exclude_selected": false, "users": [123],
"exclude_users": [456]}`; with no category set, all chats apply.

## `GET /business`

Business snapshot: Premium flag, opening hours, location, greeting
and away automations, intro, sponsored-messages toggle.

## `GET /business/timezones`

Timezones accepted by `POST /business/hours`.

## `POST /business/hours`

```json
{"timezone_id": "Asia/Tehran", "spec": "mon 09:00-18:00, fri 22:00-sat 02:00"}
```

or `{"timezone_id": "...", "weekly_open": [{"start_minute": 540,
"end_minute": 1080}]}` (minutes of the week), or `{"clear": true}`.
Intervals are validated and merged client-side per the official
algorithm.

## `POST /business/location`

`{"address": "...", "lat": 35.7, "long": 51.4}` (geo optional) or
`{"clear": true}`.

## `POST /business/greeting`

`{"shortcut_id": 1, "no_activity_days": 0, "recipients": {...}}` or
`{"clear": true}`.

## `POST /business/away`

`{"shortcut_id": 1, "schedule": "always|outside_work_hours|custom",
"start_date": 0, "end_date": 0, "offline_only": false,
"recipients": {...}}` or `{"clear": true}`.

## `POST /business/intro`

`{"title": "...", "description": "...", "sticker_id": 0,
"sticker_hash": 0}` or `{"clear": true}`.

## `GET /business/links`

List business chat links with view counts.

## `POST /business/links/create` / `/edit` / `/delete` / `/resolve`

Create: `{"message": "...", "title": "..."}`. Edit/delete/resolve
take `{"slug": "..."}` (a full link works too); edit also takes the
new `message`/`title`. Resolve opens the link (increments its view
counter) and returns the peer and pre-filled message.

## `GET /business/bots`

List connected business bots with recipients and rights.

## `POST /business/bots/connect`

Connect a bot or update its settings. `rights` accepts an array of
right names, `"all"`, or a rights object. Right names: `reply`,
`read_messages`, `delete_sent_messages`, `delete_received_messages`,
`edit_name`, `edit_bio`, `edit_profile_photo`, `edit_username`,
`view_gifts`, `sell_gifts`, `change_gift_settings`,
`transfer_and_upgrade_gifts`, `transfer_stars`, `manage_stories`.

```json
{"bot": "@mybot", "rights": ["reply", "read_messages"], "recipients": {"existing_chats": true, "new_chats": true}}
```

## `POST /business/bots/disconnect` / `/confirm`

`{"bot": "@mybot"}` — disconnect fully, or confirm a pending
connection request.

## `POST /business/bots/pause`

`{"chat": "...", "paused": true}` — pause/resume bot handling for
one chat.

## `POST /business/bots/disable-peer`

`{"chat": "..."}` — permanently disconnect one chat from bots.

## `POST /business/ads` / `POST /business/folder-tags`

`{"enabled": true}` — sponsored-messages toggle / folder tags.

## `POST /business/emoji-status`

`{"document_id": 123}` or `{"clear": true}`.

## `GET /quick-replies`

List quick-reply shortcuts.

## `GET /quick-replies/messages?shortcut_id=N`

Messages stored in a shortcut (shortcut message IDs live in their
own sequence).

## `POST /quick-replies/add`

`{"shortcut": "name", "text": "..."}` creates the shortcut if
needed; `{"shortcut_id": 1, "text": "..."}` appends to an existing
one. Returns `shortcut_id` and `message_id`.

## `POST /quick-replies/send`

`{"chat": "...", "shortcut_id": 1, "ids": [1, 2]}` — empty `ids`
sends all shortcut messages.

## `POST /quick-replies/edit`

`{"shortcut_id": 1, "id": 2, "text": "..."}`.

## `POST /quick-replies/delete-messages`

`{"shortcut_id": 1, "ids": [1, 2]}`.

## `POST /quick-replies/rename` / `/reorder` / `/delete` / `/check`

Rename: `{"shortcut_id": 1, "name": "..."}`. Reorder:
`{"order": [1, 2, 3]}`. Delete: `{"shortcut_id": 1}`. Check:
`{"name": "..."}` returns `{"available": true}`.

## `GET /proxy` / `POST /proxy`

The user proxy setting (Telegram Desktop-style), stored in `proxy.json`
(0600). `GET` returns the current setting with secrets masked:

```json
{"ok": true, "proxy": {"type": "socks5", "host": "127.0.0.1", "port": 1080, "has_password": true, "has_secret": false}}
```

`POST` sets it. Body:

```json
{"type": "socks5", "host": "127.0.0.1", "port": 1080, "username": "alice", "password": "s3cret"}
{"type": "mtproto", "host": "1.2.3.4", "port": 443, "secret": "dd00000000000000000000000000000000"}
```

`type` is `none`, `socks5`, `http` or `mtproto`. The secret is a hex
string (simple, `dd`-secured or `ee`-TLS). A change applies on the
next daemon start; the running daemon keeps its existing connection.

## `POST /proxy/clear`

Removes the user proxy setting (back to `none`).

## `POST /proxy/test`

Verifies the configured proxy reaches Telegram: a throwaway client
performs the full MTProto handshake through the proxy chain. It never
logs in and never touches the daemon's session. Response:

```json
{"ok": true, "proxy": {"type": "socks5", "host": "127.0.0.1", "port": 1080, "has_password": true}, "reachable": true}
```

## `POST /proxy/import`

Imports a proxy from a share link. Body: `{"link": "https://t.me/proxy?server=...&port=...&secret=..."}`.
Accepts `t.me/proxy`, `t.me/socks`, `tg://proxy` and `tg://socks` links.

## `GET /events?limit=50`

The most recent real-time events (new messages received while the
daemon runs), oldest first. Every event has a stable unique ID
(`<chat_id>:<message_id>`) and events are deduplicated on append, so
the same message is never stored twice. The ring survives daemon
restarts: recent events are reloaded from `events.jsonl` on startup.

`?after=<id>` returns only events after that ID, for resuming from a
cursor; the response carries the cursor of the last returned event
(`""` when there are no events after the cursor).

```json
{
  "ok": true,
  "cursor": "987654321:44",
  "events": [
    {
      "id": "987654321:44",
      "type": "new_message",
      "time": "2026-12-04T21:00:00Z",
      "chat_id": 987654321,
      "chat_title": "Reports",
      "from_id": 111222333,
      "from_name": "Alice",
      "message_id": 44,
      "text": "hello",
      "out": false,
      "auto_read": true
    }
  ]
}
```

`auto_read` is present and `true` when the daemon marked that message
as read on arrival (auto-read enabled and the read succeeded).
Media-only messages (no text) are emitted too, with a `media` field
(`photo`, `video`, `sticker`, `voice`, `document`, …) instead of
`text`.

## `GET /auto-read` / `POST /auto-read`

The auto-read flag: when on (the default), the daemon marks every new
incoming message as read as soon as it arrives, like a human client
opening the chat. Outgoing (own) messages are never auto-read. The
flag is stored in `auto-read.json` (0600) and takes effect
immediately — no daemon restart needed. `POST` body:
`{"enabled": true}`.

```json
{"ok": true, "auto_read": {"enabled": true}}
```

## `GET /allowlist` / `POST /allowlist/add` / `POST /allowlist/remove`

The chat allowlist: which chats the daemon and CLI may read from or
send to. Entries are numeric chat IDs or usernames (with or without
`@`, `t.me/` links work too). An empty list means "allow all"
(backward compatible) — the allowlist only restricts once it has at
least one entry. It is stored in `allowlist.json` (0600) and enforced
on `/read`, `/send`, `/send-photo`, `/send-video`, `/click` and the `/settings/block` and
`/settings/unblock` writes. A blocked request gets HTTP 403
(`not_allowed`).

```json
{"ok": true, "allowlist": {"chats": ["8629398713", "@u7fb8653a"]}}
```

Add/remove bodies: `{"chat": "..."}`. Adding a chat that is already
listed is a no-op.

## Audit log

Every mutating API/CLI action is appended to `audit.jsonl` (0600) in
the config directory as one JSON line per action: time, action, chat,
result (`ok` or `error: …`), and a detail string when relevant.
Auto-read itself is not audited — it would flood the log. The log is
local only and is never committed to the repo.

```json
{"time": "2026-12-05T09:56:24Z", "action": "send", "chat": "8629398713", "result": "ok", "detail": "reply_to=22"}
```

## Errors

| HTTP | `code` | Meaning |
|---|---|---|
| 400 | `bad_request` | missing/invalid parameters |
| 401 | `unauthorized` | missing or wrong Bearer token |
| 403 | `not_allowed` | chat is not in the allowlist |
| 405 | `method_not_allowed` | wrong HTTP method |
| 503 | `not_logged_in` | session is not authorized |
| 503 | `telegram_error` | Telegram RPC failed (message has details) |
| 503 | `proxy_error` | proxy config invalid, or `POST /proxy/test` failed |

Proxy routes never return secret values: `GET /proxy` and the
`POST /proxy` responses carry only `has_password` / `has_secret` flags.

## Bot connector: the agent's full control panel in Telegram

AgentGram gives the agent its own Telegram bot as its complete
control panel in Telegram — not approval-only. The owner chats with
the agent in the bot (text and media both ways), watches and
controls its tasks with glass buttons, answers approval cards,
receives result notifications, and changes bot settings in-bot.
Everyone else is ignored entirely: no reply, no event. The standard flow, with an approval card at every
sensitive step:

1. **Setup.** The agent proposes a bot name and username; the user may
   suggest their own instead. The user either connects an existing
   bot (token in a secure file or `GRAMAGENT_BOT_TOKEN`, verified with
   `getMe`) or lets AgentGram create one through @BotFather
   (`/newbot`, name, username; a taken username is reported clearly
   and fixing it needs a fresh approval card). Nothing is created or
   connected before the user's explicit approval.
2. **Connecting an existing bot** sends the approval card from that
   same bot, with glass buttons «✅ تأیید می‌کنم» / «❌ رد می‌کنم», to
   the owner (`owner_chat_id`, or the approver `chat` resolved to its
   user ID). Only the owner's click counts; the card is edited in
   place with the decision, and settings/token are stored only after
   approval — deny or expiry stores nothing. If the owner has not
   started the bot yet, setup fails with the `https://t.me/<username>`
   link to open and Start first, and nothing is stored.
3. **Cards before a bot exists** (creating a new bot) go from the
   AgentGram account to the approver's chat; a user account cannot
   send glass buttons, and the card says so honestly. The user
   decides by replying «تأیید»/«رد» (approve/deny) to that exact
   message, and the card is edited in place with the decision. Once
   the bot exists, every later card is a glass-button card in the bot.
4. **Pairing.** With an explicit `owner_chat_id` the owner is bound
   at setup. Without one on a newly created bot, setup returns a
   one-time `pairing_code` (only its hash is stored, 30-minute
   expiry); the first private chat that sends the code in the bot
   becomes the only owner.
5. **Cards after setup** arrive in the bot with glass (inline)
   buttons and the exact destination. After the click the message is
   edited in place: buttons removed, «✅ تأیید شد»/«❌ رد شد» added.
   Pending cards are also listed under `/approvals` in the bot and
   `GET /bot/approvals`.
6. **The panel.** `/start` opens the main menu (status, tasks,
   pending approvals, settings, help; registered with
   `setMyCommands`). Menu buttons edit the message in place. Owner
   chat/media/clicks queue as panel events for the agent's long-poll;
   owner media is downloaded into the data directory (`bot-media/`,
   0600) and the event carries its path. Tasks registered by the
   agent can be paused/resumed/cancelled by the owner; the decision
   arrives as a `task_action` event and the task message edits in
   place on status changes. Settings (notifications on/off, approval
   timeout, fa/en bot language) persist in `bot-panel.json` (0600)
   and apply for real: notifications off suppresses `/bot/notify`
   unless `urgent`.
7. Requests persist in `approvals.json` (0600), survive a daemon
   restart, and expire (default 5 minutes, max 1 hour); expired cards
   are edited in place too. The bot token lives only in
   `bot-token.env` (0600) and never appears in any response or log.

Honest boundary: this is AgentGram's own approval flow. It does not
replace another app's built-in approval card (for example Muse's
system card for site access, login or payment): such a card can only
be decided inside that app, unless that app itself connects to this
API and treats the Telegram decision as its own.

### `POST /bot/setup`

Connect or create the bot. Waits for the user's approval card.

```json
{"mode": "create", "name": "Agent Assistant", "username": "agent_assistant_bot", "owner_chat_id": 123456789, "chat": "@owner"}
{"mode": "connect", "token_file": "/path/to/bot-token.env", "owner_chat_id": 123456789, "chat": "@owner"}
```

CLI equivalent (proposes name/username, accepts the user's own
suggestion, then the same approval card):

```bash
gramagent bot-setup --agent-name Luna --owner-chat-id 123456789 --chat @owner
gramagent bot-setup --mode connect --token-file /path/to/bot-token.env --owner-chat-id 123456789 --chat @owner
```

### `GET /bot/status`

```json
{"ok": true, "bot": {"connected": true, "username": "agent_assistant_bot", "bot_id": 4242, "owner_chat_id": 123456789, "running": true}}
```

CLI: `gramagent bot-status`.

### `POST /bot/approvals` (alias `POST /approvals`)

Create an approval card. `chat` (the approver) is only needed before
a bot is connected.

```json
{"title": "Open a site", "details": "First page only, no login", "destination": "www.example.com", "timeout_seconds": 300}
```

CLI: `gramagent bot-approve-request --title "Open a site" --destination www.example.com --wait 120`.

### `GET /bot/approvals/:id?wait=<seconds>` (alias `GET /approvals/:id`)

Read the card; with `wait` it long-polls until the user decides or
the wait runs out (the card is returned still `pending` then).

### `POST /bot/send`

`{"text": "..."}` messages the owner through the bot.
CLI: `gramagent bot-send --text "..."`.

### `GET /bot/messages?wait=<seconds>&after=<id>`

Long-poll the owner-event inbox: chat messages, media (with the
downloaded local `media_path` and caption), menu/task/notify button
clicks, approval decisions, commands and pairing. IDs increase
monotonically; pass the last `next_after` as the next cursor.

```bash
gramagent bot-listen --wait 25 --after 0
# owner: «سلام، ویدیو رو بساز»  ->  {"type":"message","text":"سلام، ویدیو رو بساز",...}
gramagent bot-typing
gramagent bot-reply --text "شروع کردم" --reply-to 10
```

### `POST /bot/reply`, `POST /bot/typing`, `POST /bot/edit`

Chat surface: `{"text": "...", "reply_to": 10}` replies (threaded),
typing shows "typing…", `{"message_id": 11, "text": "..."}` edits an
agent-sent message.

### `POST /bot/media`

`{"path": "/home/user/workspace/result.mp4", "caption": "نتیجه"}` sends
photo/video/voice/audio/document (kind by extension or `"kind"`).
The path must live under the allowed directories
(`GRAMAGENT_PHOTO_DIRS`). CLI: `gramagent bot-media --file result.mp4`.

### `GET/POST /bot/tasks`, `POST /bot/tasks/update`

Register agent work in the owner's panel:
`{"title": "ساخت ویدیو", "status": "running"}`. The owner sees it under
`/tasks` and can pause/resume/cancel with glass buttons; the click
arrives as a `task_action` event and the agent executes it. Status
changes (`{"id": "...", "status": "done"}`) edit the panel message.
CLI: `gramagent bot-task-add --title "ساخت ویدیو"`, `bot-task-list`.

### `POST /bot/notify`

Result/news for the owner, with optional glass buttons whose clicks
arrive as callback events:

```json
{"text": "ویدیو آماده شد ✅", "buttons": [{"text": "دیدم", "action": "ack"}]}
```

Suppressed (`"sent": false`) when the owner turned notifications
off, unless `"urgent": true`. CLI: `gramagent bot-notify --text "..." --ack`.

### `GET/POST /bot/settings`

Panel preferences: `{"notifications": true,
"approval_timeout_seconds": 300, "language": "fa"}`. The owner can
also change them from `/settings` in the bot.

### `GET /bot/approvals`

Pending approval cards, the same list the owner sees under
`/approvals` in the bot.
