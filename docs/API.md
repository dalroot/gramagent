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

## `GET /read?chat=<name>&limit=20`

Messages from a chat. `chat` is a username (with or without `@`), a
phone number (`+...`), a `t.me/` link, or a numeric chat ID from the
dialog list.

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

## `POST /send`

Send a text message. Body:

```json
{"chat": "@example", "text": "hello from gramagent"}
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

`file` is a path the daemon can read on this machine. Response:

```json
{"ok": true, "message_id": 43}
```

`message_id` is 0 if Telegram did not report one.

## `GET /events?limit=50`

The most recent real-time events (new messages received while the
daemon runs), oldest first.

```json
{
  "ok": true,
  "events": [
    {
      "type": "new_message",
      "time": "2026-12-04T21:00:00Z",
      "chat_id": 987654321,
      "chat_title": "Reports",
      "from_id": 111222333,
      "from_name": "Alice",
      "message_id": 44,
      "text": "hello",
      "out": false
    }
  ]
}
```

## Errors

| HTTP | `code` | Meaning |
|---|---|---|
| 400 | `bad_request` | missing/invalid parameters |
| 401 | `unauthorized` | missing or wrong Bearer token |
| 405 | `method_not_allowed` | wrong HTTP method |
| 503 | `not_logged_in` | session is not authorized |
| 503 | `telegram_error` | Telegram RPC failed (message has details) |
