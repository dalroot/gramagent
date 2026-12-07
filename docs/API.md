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
on `/read`, `/send`, `/send-photo`, `/send-video` and the `/settings/block` and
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
