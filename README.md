# GramAgent

**GramAgent** is an independent, unofficial Telegram client built for AI
agents. It is a headless, always-on daemon that acts as a real Telegram
user account over MTProto — like Telegram Desktop, but with no UI and an
API made for agents instead of humans.

- One persistent MTProto connection (no login on every call)
- Real-time new-message events (push, not polling)
- Local HTTP API on `127.0.0.1` only, Bearer-token authenticated
- CLI for one-shot commands (`whoami`, `chats`, `read`, `send`, …)
- Written in Go with [gotd/td](https://github.com/gotd/td)

> GramAgent is not affiliated with Telegram. See
> [Telegram API Terms](#telegram-api-terms) below.

## Status

MVP — `v0.1.0-dev`. The daemon, login flows, local API and event feed
are implemented. Channel management, BotFather automation and media
upload are phase 2 (the package layout is ready for them). Nothing here
has been run against a real Telegram account yet: login requires your
own credentials, which are never bundled or requested by the program.

## Install

Requires Go 1.24+.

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

## Quickstart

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
   in `~/.config/gramagent/.env`):

```sh
export GRAMAGENT_APP_ID=123456
export GRAMAGENT_APP_HASH=0123456789abcdef0123456789abcdef
```

2. Run the daemon:

```sh
./gramagent daemon
```

The local API listens on `127.0.0.1:8089`. The Bearer token is stored
in `~/.config/gramagent/.env` (`GRAMAGENT_API_TOKEN`, 0600).

3. Use it:

```sh
curl -H "Authorization: Bearer $(grep GRAMAGENT_API_TOKEN ~/.config/gramagent/.env | cut -d= -f2)" \
  http://127.0.0.1:8089/whoami

./gramagent chats --limit 10
./gramagent read --chat @example --limit 5
./gramagent send --chat @example --text "hello from gramagent"
./gramagent send-photo --chat @example --file /tmp/photo.jpg --caption "hi"
./gramagent settings
./gramagent settings-profile --about "hello"
./gramagent settings-privacy --key last_seen --rule contacts
./gramagent events --limit 10
```

One-shot commands (`whoami`, `chats`, `read`, `send`, `settings`)
print JSON on stdout and need no running daemon — they open their own
connection. `status` always exits 0 and reports the login state in JSON.

## Configuration

| Variable | Default | Description |
|---|---|---|
| `GRAMAGENT_APP_ID` | built-in | Telegram `api_id` (override to use your own app) |
| `GRAMAGENT_APP_HASH` | built-in | Telegram `api_hash` (override to use your own app) |
| `GRAMAGENT_SESSION` | `~/.config/gramagent/session` | Session file |
| `GRAMAGENT_API_ADDR` | `127.0.0.1:8089` | Local API address (loopback only) |
| `GRAMAGENT_API_TOKEN` | generated | Local API Bearer token |
| `GRAMAGENT_CONFIG_DIR` | `tdata/` if portable, else `~/.config/gramagent` | Session + `.env` |
| `GRAMAGENT_DATA_DIR` | `tdata/` if portable, else `~/.local/share/gramagent` | `events.jsonl` |

Credentials are read from the environment first, then from `.env`.
They are never logged and never appear in API responses.

The client dials Telegram through the proxy from the environment
(`GRAMAGENT_PROXY`, then `ALL_PROXY` / `HTTP_PROXY`) via HTTP CONNECT,
falling back to a direct connection when no proxy is set. Some networks
only allow proxied egress, where a direct MTProto dial is dropped.

## Layout

```
cmd/gramagent/        CLI entrypoint (login, daemon, status, whoami, chats, read, send, events, settings)
internal/config/      env + .env config, token generation (0600)
internal/session/     MTProto session file storage (0600)
internal/client/      gotd wrapper: status, dialogs, history, send, settings
internal/auth/        phone-code login, QR login
internal/api/         local HTTP API (127.0.0.1 only, Bearer token)
internal/events/      real-time event sink (events.jsonl + ring buffer)
internal/daemon/      always-on wiring: client + updates + API
docs/                 ARCHITECTURE.md, API.md
```

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) and
[docs/API.md](docs/API.md). The full plan is in [PLAN.md](PLAN.md).

## Telegram API Terms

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

## License

MIT — see [LICENSE](LICENSE).
