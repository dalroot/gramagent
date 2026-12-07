// Command gramagent is the GramAgent CLI: an unofficial Telegram client
// for AI agents.
//
// Usage:
//
//	gramagent <command> [flags]
//
// Commands:
//
//	version   print the version
//	status    report login/session state (works without credentials)
//	login     create a session (phone code or QR)
//	daemon    run the always-on daemon (local API + real-time events)
//	whoami    print the logged-in account
//	chats     list recent dialogs
//	read      read messages from a chat
//	export    export a chat's full history to a JSON file
//	send      send a text message
//	send-photo send a photo
//	join      join a private channel/group via invite link
//	allowlist chat allowlist (show, add, remove)
//	proxy     user proxy setting (SOCKS5, HTTP, MTProto)
//	auto-read auto-read new messages (on/off/status)
//	settings  full account settings (read and write)
//	events    show recent real-time events
//
// Machine-readable commands (status, whoami, chats, read, send, events)
// print JSON on stdout. Errors go to stderr and exit non-zero, except
// status, which always exits 0 and reports the state in JSON.
//
// Configuration comes from environment variables (see README.md).
// Telegram credentials are never passed as command-line arguments.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gotd/td/tg"

	"github.com/dalroot/gramagent/internal/audit"
	"github.com/dalroot/gramagent/internal/auth"
	"github.com/dalroot/gramagent/internal/client"
	"github.com/dalroot/gramagent/internal/config"
	"github.com/dalroot/gramagent/internal/daemon"
	"github.com/dalroot/gramagent/internal/events"
	"github.com/dalroot/gramagent/internal/session"
	"github.com/dalroot/gramagent/internal/version"
)

// oneShotTimeout bounds a single Telegram operation.
const oneShotTimeout = 30 * time.Second

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	if cmd == "-h" || cmd == "--help" || cmd == "help" {
		usage()
		return
	}

	var err error
	switch cmd {
	case "version":
		fmt.Printf("gramagent %s\n", version.Version)
	case "status":
		err = cmdStatus()
	case "login":
		err = cmdLogin(args)
	case "daemon":
		err = cmdDaemon()
	case "whoami":
		err = cmdWhoami()
	case "chats":
		err = cmdChats(args)
	case "read":
		err = cmdRead(args)
	case "export":
		err = cmdExport(args)
	case "download":
		err = cmdDownload(args)
	case "send":
		err = cmdSend(args)
	case "send-photo":
		err = cmdSendPhoto(args)
	case "send-video":
		err = cmdSendVideo(args)
	case "join":
		err = cmdJoin(args)
	case "allowlist":
		err = cmdAllowlist(args)
	case "proxy":
		err = cmdProxy(args)
	case "auto-read":
		err = cmdAutoRead(args)
	case "settings":
		err = cmdSettings(args)
	case "settings-profile":
		err = cmdSettingsProfile(args)
	case "settings-username":
		err = cmdSettingsUsername(args)
	case "settings-privacy":
		err = cmdSettingsPrivacy(args)
	case "settings-notify":
		err = cmdSettingsNotify(args)
	case "settings-block":
		err = cmdSettingsBlock(args)
	case "settings-unblock":
		err = cmdSettingsUnblock(args)
	case "settings-revoke":
		err = cmdSettingsRevoke(args)
	case "settings-photo":
		err = cmdSettingsPhoto(args)
	case "settings-photo-delete":
		err = cmdSettingsPhotoDelete(args)
	case "events":
		err = cmdEvents(args)
	default:
		fmt.Fprintf(os.Stderr, "gramagent: unknown command %q\n\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "gramagent: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`gramagent — unofficial Telegram client for AI agents

Usage:
  gramagent <command> [flags]

Commands:
  version              print the version
  status               report login/session state (JSON, always exits 0)
  login [--qr] [--phone +123...]
                       create a session interactively
  daemon               run the always-on daemon (API on 127.0.0.1:8089)
  whoami               print the logged-in account (JSON)
  chats [--limit N]    list recent dialogs (JSON)
  read --chat X [--limit N] [--offset-id ID]
                       read messages from a chat (JSON)
  export --chat X [--out dir] [--format json|html|both|legacy]
                       [--from DATE] [--to DATE] [--media LIST]
                       [--no-media] [--size-limit MB] [--max N]
                       export a chat in the official Telegram Desktop
                       format (result.json + messages.html + media);
                       --format legacy writes the old JSON array
  download --chat X --message-id N [--out dir]
                       download a photo message to a file (JSON)
  send --chat X --text "..."
                       send a text message (JSON)
  send-photo --chat X --file /path/img.jpg [--caption "..."]
                       send a photo (JSON)
  send-video --chat X --file /path/video.mp4 [--caption "..."]
                       send a video (JSON)
  join <t.me/+HASH or HASH>
                       join a private channel/group via invite link (JSON)
  proxy show           show the user proxy setting (JSON, secrets masked)
  proxy set --type socks5|http|mtproto --host H --port P
                       [--user U --pass W] [--secret S]
                       set the user proxy (JSON; applies on next daemon start)
  proxy clear          remove the user proxy (JSON)
  proxy test           verify the proxy reaches Telegram (JSON)
  proxy import <t.me/proxy?...|t.me/socks?...|tg://...>
                       import a proxy from a share link (JSON)
  auto-read on|off|status
                       auto-read new messages (JSON; default on, no restart needed)
  settings             full account settings snapshot (JSON)
  settings-profile [--first-name X] [--last-name Y] [--about Z]
                       update profile fields (JSON)
  settings-username --username X
                       set username (empty removes it) (JSON)
  settings-privacy --key K --rule everybody|contacts|nobody
                       [--allow 1,2] [--deny 3,4]
                       set a privacy rule (JSON)
  settings-notify [--chat X] [--show-previews true|false]
                       [--silent true|false] [--mute-until N]
                       read or update notification settings (JSON)
  settings-block --chat X
                       block a peer (JSON)
  settings-unblock --chat X
                       unblock a peer (JSON)
  settings-revoke --hash N
                       terminate a session (JSON)
  settings-photo --file /path/img.jpg
                       set the profile photo (JSON)
  settings-photo-delete
                       delete the current profile photo (JSON)
  events [--limit N]   show recent real-time events (JSON)

Configuration (environment):
  GRAMAGENT_APP_ID     Telegram api_id (optional: built-in default)
  GRAMAGENT_APP_HASH   Telegram api_hash (optional: built-in default)
  GRAMAGENT_SESSION    session file (default ~/.config/gramagent/session)
  GRAMAGENT_API_ADDR   local API address (default 127.0.0.1:8089)
  GRAMAGENT_API_TOKEN  local API token (generated on first run)
`)
}

// printJSON writes v as indented JSON to stdout.
func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

// loadConfig loads configuration, creating directories and the API token
// on first run.
func loadConfig() (config.Config, error) {
	return config.Load()
}

// auditCLI records a mutating CLI action in the audit log. Best
// effort: a failed write never fails the action.
func auditCLI(cfg config.Config, action, chat, result, detail string) {
	_ = audit.Log(cfg.AuditPath, audit.Entry{Action: action, Chat: chat, Result: result, Detail: detail})
}

// checkAllowedCLI enforces the chat allowlist for a one-shot CLI
// action. An empty allowlist allows everything.
func checkAllowedCLI(ctx context.Context, c *client.Client, cfg config.Config, chat string) error {
	allowed, err := c.AllowChat(ctx, cfg.AllowlistPath, chat)
	if err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("chat %q is not in the allowlist", chat)
	}
	return nil
}

// openClient builds a one-shot client and starts it.
func openClient(ctx context.Context, cfg config.Config) (*client.Client, error) {
	storage, err := session.NewFileStorageWithPassphrase(cfg.SessionPath, cfg.SessionPassphrase)
	if err != nil {
		return nil, err
	}
	c, err := client.New(cfg, storage, nil)
	if err != nil {
		return nil, err
	}
	if err := c.Start(ctx); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

// cmdStatus reports state without requiring credentials. It always
// exits 0.
func cmdStatus() error {
	cfg, err := loadConfig()
	if err != nil {
		printJSON(map[string]any{"ok": false, "logged_in": false, "error": err.Error()})
		return nil
	}
	out := map[string]any{
		"ok":             true,
		"configured":     cfg.Configured(),
		"session_exists": session.Exists(cfg.SessionPath),
		"logged_in":      false,
	}
	if !cfg.Configured() {
		out["reason"] = "telegram API credentials are not configured"
		printJSON(out)
		return nil
	}
	if !session.Exists(cfg.SessionPath) {
		out["reason"] = "no session file; run `gramagent login` first"
		printJSON(out)
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		out["reason"] = err.Error()
		printJSON(out)
		return nil
	}
	defer c.Close()
	st, err := c.Status(ctx)
	if err != nil {
		out["reason"] = err.Error()
		printJSON(out)
		return nil
	}
	out["logged_in"] = st.Authorized
	if st.User != nil {
		out["user"] = client.FromTGUser(st.User)
	}
	printJSON(out)
	return nil
}

// cmdLogin creates a session interactively.
func cmdLogin(args []string) error {
	fs := flag.NewFlagSet("login", flag.ContinueOnError)
	qr := fs.Bool("qr", false, "log in with a QR code")
	phone := fs.String("phone", "", "phone number for code login")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if !cfg.Configured() {
		return fmt.Errorf("telegram API credentials are not configured (set GRAMAGENT_APP_ID and GRAMAGENT_APP_HASH)")
	}
	storage, err := session.NewFileStorageWithPassphrase(cfg.SessionPath, cfg.SessionPassphrase)
	if err != nil {
		return err
	}
	ctx := context.Background()

	if *qr {
		dispatcher := tg.NewUpdateDispatcher()
		c, err := client.New(cfg, storage, dispatcher)
		if err != nil {
			return err
		}
		return c.Run(ctx, func(ctx context.Context) error {
			return auth.QRLogin(ctx, c.API(), dispatcher, cfg.AppID, cfg.AppHash)
		})
	}

	c, err := client.New(cfg, storage, nil)
	if err != nil {
		return err
	}
	return c.Run(ctx, func(ctx context.Context) error {
		return auth.PhoneLogin(ctx, c.TG(), *phone)
	})
}

// cmdDaemon runs the always-on daemon until interrupted.
func cmdDaemon() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := daemon.Run(ctx, cfg); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "gramagent: daemon stopped")
	return nil
}

// cmdWhoami prints the logged-in account.
func cmdWhoami() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), oneShotTimeout)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	u, err := c.Self(ctx)
	if err != nil {
		return err
	}
	printJSON(map[string]any{"ok": true, "user": client.FromTGUser(u)})
	return nil
}

// cmdChats lists recent dialogs.
func cmdChats(args []string) error {
	fs := flag.NewFlagSet("chats", flag.ContinueOnError)
	limit := fs.Int("limit", 20, "number of dialogs")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), oneShotTimeout)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	dialogs, err := c.Dialogs(ctx, *limit)
	if err != nil {
		return err
	}
	if dialogs == nil {
		dialogs = []client.Dialog{}
	}
	printJSON(map[string]any{"ok": true, "chats": dialogs})
	return nil
}

// cmdRead reads messages from a chat.
func cmdRead(args []string) error {
	fs := flag.NewFlagSet("read", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat username, phone or t.me link")
	limit := fs.Int("limit", 20, "number of messages")
	offsetID := fs.Int("offset-id", 0, "message ID to page before (0 = newest)")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*chat) == "" {
		return fmt.Errorf("read: --chat is required")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), oneShotTimeout)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := checkAllowedCLI(ctx, c, cfg, *chat); err != nil {
		return err
	}
	msgs, err := c.History(ctx, *chat, *limit, *offsetID)
	if err != nil {
		return err
	}
	auditCLI(cfg, "read", *chat, "ok", "")
	if msgs == nil {
		msgs = []client.Message{}
	}
	printJSON(map[string]any{"ok": true, "messages": msgs})
	return nil
}

// cmdExport exports a chat in the official Telegram Desktop format
// (result.json and/or messages.html with media files), or --format
// legacy for the old GramAgent JSON array.
// Usage: export --chat X [--out dir] [--format json|html|both|legacy]
//
//	[--from YYYY-MM-DD] [--to YYYY-MM-DD]
//	[--media photos,videos,voice,round,stickers,gifs,files]
//	[--no-media] [--size-limit MB] [--max N]
func cmdExport(args []string) error {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat username, phone, t.me link or numeric chat ID")
	out := fs.String("out", "", "output directory (official) or JSON file (legacy)")
	format := fs.String("format", "both", "json, html, both or legacy")
	from := fs.String("from", "", "export messages from this date (YYYY-MM-DD or RFC3339)")
	to := fs.String("to", "", "export messages up to this date (YYYY-MM-DD or RFC3339)")
	media := fs.String("media", "", "comma-separated media types to include (default: all)")
	noMedia := fs.Bool("no-media", false, "skip all media")
	sizeLimit := fs.Int64("size-limit", 0, "max MB per file (0 = unlimited)")
	max := fs.Int("max", 0, "max messages (0 = all)")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*chat) == "" {
		return fmt.Errorf("export: --chat is required")
	}
	switch *format {
	case "json", "html", "both", "legacy":
	default:
		return fmt.Errorf("export: unknown --format %q (want json, html, both or legacy)", *format)
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := checkAllowedCLI(ctx, c, cfg, *chat); err != nil {
		return err
	}
	if *format == "legacy" {
		return cmdExportLegacy(ctx, c, cfg, *chat, *out, *max)
	}
	fromT, err := parseExportDate(*from, true)
	if err != nil {
		return fmt.Errorf("export: --from: %w", err)
	}
	toT, err := parseExportDate(*to, false)
	if err != nil {
		return fmt.Errorf("export: --to: %w", err)
	}
	var mediaMap map[string]bool
	switch {
	case *noMedia:
		mediaMap = map[string]bool{}
	case strings.TrimSpace(*media) != "":
		mediaMap = map[string]bool{}
		for _, name := range strings.Split(*media, ",") {
			name = strings.TrimSpace(name)
			switch name {
			case "photos", "videos", "voice", "round", "stickers", "gifs", "files":
				mediaMap[name] = true
			default:
				return fmt.Errorf("export: unknown media type %q", name)
			}
		}
	}
	outDir := strings.TrimSpace(*out)
	if outDir == "" {
		outDir = fmt.Sprintf("export-%s-%s", sanitizeFilename(*chat), time.Now().Format("20060102-150405"))
	}
	rep, err := c.ExportChatOfficial(ctx, *chat, client.ExportOptions{
		Format:    client.ExportFormat(*format),
		From:      fromT,
		To:        toT,
		Media:     mediaMap,
		SizeLimit: *sizeLimit * 1024 * 1024,
		Max:       *max,
		OutDir:    outDir,
	})
	if err != nil {
		return err
	}
	auditCLI(cfg, "export", *chat, "ok", strconv.Itoa(rep.MessageCount))
	printJSON(map[string]any{
		"ok": true, "chat": rep.ChatName, "chat_type": rep.ChatType,
		"format": *format, "message_count": rep.MessageCount,
		"media_files": rep.MediaFiles, "media_skipped": rep.MediaSkipped,
		"dir": rep.Dir, "result_json": rep.ResultJSON, "messages_html": rep.MessagesHTML,
	})
	return nil
}

// parseExportDate parses a YYYY-MM-DD or RFC3339 date. A bare date
// means the start of the day (from) or the end of the day (to).
func parseExportDate(s string, isFrom bool) (time.Time, error) {
	if strings.TrimSpace(s) == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		if isFrom {
			return t, nil
		}
		return t.Add(24*time.Hour - time.Second), nil
	}
	return time.Parse(time.RFC3339, s)
}

// cmdExportLegacy is the old GramAgent export: one JSON file holding
// an array of simplified message records (oldest first).
func cmdExportLegacy(ctx context.Context, c *client.Client, cfg config.Config, chat, out string, max int) error {
	msgs, err := c.ExportHistory(ctx, chat, max)
	if err != nil {
		return err
	}
	auditCLI(cfg, "export", chat, "ok", strconv.Itoa(len(msgs)))
	if strings.TrimSpace(out) == "" {
		out = fmt.Sprintf("export-%s-%s.json", sanitizeFilename(chat), time.Now().Format("20060102-150405"))
	}
	data, err := json.MarshalIndent(msgs, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, data, 0o600); err != nil {
		return err
	}
	printJSON(map[string]any{"ok": true, "chat": chat, "format": "legacy", "count": len(msgs), "file": out})
	return nil
}

// cmdDownload downloads a photo message. Usage:
// download --chat X --message-id N [--out dir]
func cmdDownload(args []string) error {
	fs := flag.NewFlagSet("download", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat username, phone, t.me link or numeric chat ID")
	messageID := fs.Int("message-id", 0, "message ID of the photo to download")
	out := fs.String("out", ".", "output directory (created if needed)")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*chat) == "" || *messageID <= 0 {
		return fmt.Errorf("download: --chat and --message-id are required")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := checkAllowedCLI(ctx, c, cfg, *chat); err != nil {
		return err
	}
	res, err := c.DownloadPhoto(ctx, *chat, *messageID, *out)
	if err != nil {
		return err
	}
	auditCLI(cfg, "download", *chat, "ok", res.Path)
	printJSON(map[string]any{"ok": true, "chat": *chat, "message_id": res.MessageID, "path": res.Path, "width": res.Width, "height": res.Height, "bytes": res.Bytes, "size_type": res.SizeType})
	return nil
}

// sanitizeFilename keeps only filename-safe characters.
func sanitizeFilename(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "chat"
	}
	return b.String()
}

// cmdSend sends a text message. Usage: send --chat X --text "..."
// [--reply-to <id>] or: send <chat> <text...>
func cmdSend(args []string) error {
	fs := flag.NewFlagSet("send", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat username, phone or t.me link")
	text := fs.String("text", "", "message text")
	replyTo := fs.Int("reply-to", 0, "message ID to reply to (threaded reply)")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	rest := fs.Args()
	if *chat == "" && len(rest) >= 2 {
		*chat = rest[0]
		*text = strings.Join(rest[1:], " ")
	}
	if strings.TrimSpace(*chat) == "" || strings.TrimSpace(*text) == "" {
		return fmt.Errorf("send: --chat and --text are required (or: send <chat> <text>)")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), oneShotTimeout)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := checkAllowedCLI(ctx, c, cfg, *chat); err != nil {
		auditCLI(cfg, "send", *chat, "error: not in allowlist", "")
		return err
	}
	id, err := c.SendReply(ctx, *chat, *text, *replyTo)
	if err != nil {
		auditCLI(cfg, "send", *chat, "error: "+err.Error(), "")
		return err
	}
	detail := ""
	if *replyTo > 0 {
		detail = fmt.Sprintf("reply_to=%d", *replyTo)
	}
	auditCLI(cfg, "send", *chat, "ok", detail)
	printJSON(map[string]any{"ok": true, "message_id": id})
	return nil
}

// cmdSendPhoto sends a photo. Usage:
// send-photo --chat X --file /path/img.jpg [--caption "..."]
func cmdSendPhoto(args []string) error {
	fs := flag.NewFlagSet("send-photo", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat username, phone, t.me link or numeric chat ID")
	file := fs.String("file", "", "local image file to send")
	caption := fs.String("caption", "", "photo caption")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if strings.TrimSpace(*chat) == "" || strings.TrimSpace(*file) == "" {
		return fmt.Errorf("send-photo: --chat and --file are required")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := checkAllowedCLI(ctx, c, cfg, *chat); err != nil {
		auditCLI(cfg, "send-photo", *chat, "error: not in allowlist", *file)
		return err
	}
	id, err := c.SendPhoto(ctx, *chat, *file, *caption)
	if err != nil {
		auditCLI(cfg, "send-photo", *chat, "error: "+err.Error(), *file)
		return err
	}
	auditCLI(cfg, "send-photo", *chat, "ok", *file)
	printJSON(map[string]any{"ok": true, "message_id": id})
	return nil
}

// cmdSendVideo sends a video. Usage:
// send-video --chat X --file /path/video.mp4 [--caption "..."]
// The 10-minute timeout covers large uploads on slow links.
func cmdSendVideo(args []string) error {
	fs := flag.NewFlagSet("send-video", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat username, phone, t.me link, numeric chat ID, or 'me' for Saved Messages")
	file := fs.String("file", "", "local video file to send")
	caption := fs.String("caption", "", "video caption")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if strings.TrimSpace(*chat) == "" || strings.TrimSpace(*file) == "" {
		return fmt.Errorf("send-video: --chat and --file are required")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := checkAllowedCLI(ctx, c, cfg, *chat); err != nil {
		auditCLI(cfg, "send-video", *chat, "error: not in allowlist", *file)
		return err
	}
	id, err := c.SendVideo(ctx, *chat, *file, *caption)
	if err != nil {
		auditCLI(cfg, "send-video", *chat, "error: "+err.Error(), *file)
		return err
	}
	auditCLI(cfg, "send-video", *chat, "ok", *file)
	printJSON(map[string]any{"ok": true, "message_id": id})
	return nil
}

// cmdJoin joins a private channel/group via an invite link or hash.
// Usage: join <t.me/+HASH or HASH>
// Note: no allowlist pre-check — a chat that has not been joined yet
// cannot be on the allowlist; the join itself is audited.
func cmdJoin(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("join: an invite link or hash is required (join <t.me/+HASH>)")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	id, title, err := c.JoinInvite(ctx, args[0])
	if err != nil {
		auditCLI(cfg, "join", args[0], "error: "+err.Error(), "")
		return err
	}
	auditCLI(cfg, "join", strconv.FormatInt(id, 10), "ok", title)
	printJSON(map[string]any{"ok": true, "chat_id": id, "title": title})
	return nil
}

// cmdAllowlist manages the chat allowlist. Subcommands: show (no
// args, or just `allowlist`), add <chat>, remove <chat>. The list is
// stored in allowlist.json (0600); an empty list allows everything.
func cmdAllowlist(args []string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if len(args) == 0 || args[0] == "show" {
		l, err := config.LoadAllowlist(cfg.AllowlistPath)
		if err != nil {
			return err
		}
		chats := l.Chats
		if chats == nil {
			chats = []string{}
		}
		printJSON(map[string]any{"ok": true, "allowlist": map[string]any{"chats": chats}})
		return nil
	}
	switch args[0] {
	case "add", "remove":
		if len(args) < 2 || strings.TrimSpace(args[1]) == "" {
			return fmt.Errorf("allowlist %s: a chat is required (numeric ID or username)", args[0])
		}
		chat := strings.TrimSpace(args[1])
		l, err := config.LoadAllowlist(cfg.AllowlistPath)
		if err != nil {
			return err
		}
		if args[0] == "add" {
			found := false
			for _, c := range l.Chats {
				if config.NormalizeChatRef(c) == config.NormalizeChatRef(chat) {
					found = true
					break
				}
			}
			if !found {
				l.Chats = append(l.Chats, chat)
			}
		} else {
			kept := l.Chats[:0]
			for _, c := range l.Chats {
				if config.NormalizeChatRef(c) != config.NormalizeChatRef(chat) {
					kept = append(kept, c)
				}
			}
			l.Chats = kept
			if l.Chats == nil {
				l.Chats = []string{}
			}
		}
		if err := config.SaveAllowlist(cfg.AllowlistPath, l); err != nil {
			return err
		}
		auditCLI(cfg, "allowlist-"+args[0], chat, "ok", "")
		printJSON(map[string]any{"ok": true, "allowlist": map[string]any{"chats": l.Chats}})
		return nil
	default:
		return fmt.Errorf("allowlist: unknown subcommand %q (show, add, remove)", args[0])
	}
}

// cmdProxy manages the user proxy setting (Telegram Desktop-style
// proxy: none, socks5, http, mtproto). Subcommands: show, set, clear,
// test, import. The setting is stored in proxy.json (0600); a change
// applies on the next daemon start (one-shot commands pick it up
// immediately because they build a fresh client each run).
func cmdProxy(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("proxy: a subcommand is required (show, set, clear, test, import)")
	}
	switch args[0] {
	case "show":
		return cmdProxyShow()
	case "set":
		return cmdProxySet(args[1:])
	case "clear":
		return cmdProxyClear()
	case "test":
		return cmdProxyTest()
	case "import":
		return cmdProxyImport(args[1:])
	default:
		return fmt.Errorf("proxy: unknown subcommand %q (show, set, clear, test, import)", args[0])
	}
}

// proxyPath loads the config and returns the proxy file path.
func proxyPath() (string, error) {
	cfg, err := loadConfig()
	if err != nil {
		return "", err
	}
	return cfg.ProxyPath, nil
}

func cmdProxyShow() error {
	path, err := proxyPath()
	if err != nil {
		return err
	}
	p, err := config.LoadProxy(path)
	if err != nil {
		return err
	}
	printJSON(map[string]any{"ok": true, "proxy": p.View()})
	return nil
}

func cmdProxySet(args []string) error {
	fs := flag.NewFlagSet("proxy set", flag.ContinueOnError)
	typ := fs.String("type", "", "socks5, http or mtproto")
	host := fs.String("host", "", "proxy host")
	port := fs.Int("port", 0, "proxy port")
	user := fs.String("user", "", "proxy username (socks5/http)")
	pass := fs.String("pass", "", "proxy password (socks5/http)")
	secret := fs.String("secret", "", "MTProto secret as hex (mtproto)")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	p := config.ProxyConfig{
		Type:     config.ProxyType(strings.ToLower(strings.TrimSpace(*typ))),
		Host:     strings.TrimSpace(*host),
		Port:     *port,
		Username: *user,
		Password: *pass,
		Secret:   strings.TrimSpace(*secret),
	}
	if err := p.Validate(); err != nil {
		return fmt.Errorf("proxy set: %w", err)
	}
	path, err := proxyPath()
	if err != nil {
		return err
	}
	if err := config.SaveProxy(path, p); err != nil {
		return err
	}
	cfg, _ := loadConfig()
	auditCLI(cfg, "proxy-set", "", "ok", string(p.Type))
	printJSON(map[string]any{
		"ok":    true,
		"proxy": p.View(),
		"note":  "applies on next daemon start (one-shot commands pick it up immediately)",
	})
	return nil
}

func cmdProxyClear() error {
	path, err := proxyPath()
	if err != nil {
		return err
	}
	if err := config.SaveProxy(path, config.ProxyConfig{Type: config.ProxyNone}); err != nil {
		return err
	}
	cfg, _ := loadConfig()
	auditCLI(cfg, "proxy-clear", "", "ok", "")
	printJSON(map[string]any{
		"ok":    true,
		"proxy": config.ProxyConfig{Type: config.ProxyNone}.View(),
		"note":  "applies on next daemon start",
	})
	return nil
}

func cmdProxyTest() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	p, err := config.LoadProxy(cfg.ProxyPath)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := client.TestProxyConnection(ctx, cfg.AppID, cfg.AppHash, p); err != nil {
		return fmt.Errorf("proxy test failed: %w", err)
	}
	printJSON(map[string]any{"ok": true, "proxy": p.View(), "reachable": true})
	return nil
}

func cmdProxyImport(args []string) error {
	if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
		return fmt.Errorf("proxy import: a link is required (t.me/proxy?..., t.me/socks?..., tg://...)")
	}
	p, err := client.ParseProxyLink(args[0])
	if err != nil {
		return fmt.Errorf("proxy import: %w", err)
	}
	path, err := proxyPath()
	if err != nil {
		return err
	}
	if err := config.SaveProxy(path, p); err != nil {
		return err
	}
	cfg, _ := loadConfig()
	auditCLI(cfg, "proxy-import", "", "ok", string(p.Type))
	printJSON(map[string]any{
		"ok":    true,
		"proxy": p.View(),
		"note":  "applies on next daemon start (one-shot commands pick it up immediately)",
	})
	return nil
}

// cmdAutoRead manages the auto-read flag (the daemon marks every new
// incoming message as read). Subcommands: on, off, status. The flag
// is stored in auto-read.json (0600); a change takes effect
// immediately with no daemon restart, because the daemon re-reads the
// flag on every new message. Default is on (missing file = on).
func cmdAutoRead(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("auto-read: a subcommand is required (on, off, status)")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	switch args[0] {
	case "on", "off":
		enabled := args[0] == "on"
		if err := config.SaveAutoRead(cfg.AutoReadPath, enabled); err != nil {
			return err
		}
		auditCLI(cfg, "auto-read", "", "ok", fmt.Sprintf("enabled=%v", enabled))
		printJSON(map[string]any{
			"ok":        true,
			"auto_read": map[string]any{"enabled": enabled},
			"note":      "applies immediately, no restart needed",
		})
		return nil
	case "status":
		enabled, err := config.LoadAutoRead(cfg.AutoReadPath)
		if err != nil {
			return err
		}
		printJSON(map[string]any{"ok": true, "auto_read": map[string]any{"enabled": enabled}})
		return nil
	default:
		return fmt.Errorf("auto-read: unknown subcommand %q (on, off, status)", args[0])
	}
}

// cmdEvents prints the most recent real-time events from events.jsonl.
// It needs no Telegram connection.
func cmdEvents(args []string) error {
	fs := flag.NewFlagSet("events", flag.ContinueOnError)
	limit := fs.Int("limit", 20, "number of events")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	f, err := os.Open(cfg.EventsPath)
	if err != nil {
		if os.IsNotExist(err) {
			printJSON(map[string]any{"ok": true, "events": []events.Event{}})
			return nil
		}
		return err
	}
	defer f.Close()
	var all []events.Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var ev events.Event
		if err := json.Unmarshal(line, &ev); err != nil {
			continue
		}
		all = append(all, ev)
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if *limit > 0 && len(all) > *limit {
		all = all[len(all)-*limit:]
	}
	if all == nil {
		all = []events.Event{}
	}
	printJSON(map[string]any{"ok": true, "events": all})
	return nil
}

// cmdSettings prints the full account settings snapshot (JSON).
func cmdSettings(args []string) error {
	fs := flag.NewFlagSet("settings", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	settings, err := c.Settings(ctx)
	if err != nil {
		return err
	}
	printJSON(map[string]any{"ok": true, "settings": settings})
	return nil
}

// setFlags returns the names of the flags actually passed on the command line.
func setFlags(fs *flag.FlagSet) map[string]bool {
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	return set
}

// cmdSettingsProfile updates profile fields. Usage:
// settings-profile [--first-name X] [--last-name Y] [--about Z]
func cmdSettingsProfile(args []string) error {
	fs := flag.NewFlagSet("settings-profile", flag.ContinueOnError)
	firstName := fs.String("first-name", "", "new first name")
	lastName := fs.String("last-name", "", "new last name (empty clears it)")
	about := fs.String("about", "", "new bio (empty clears it)")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	set := setFlags(fs)
	if len(set) == 0 {
		return fmt.Errorf("settings-profile: set at least one of --first-name, --last-name, --about")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), oneShotTimeout)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	upd := client.ProfileUpdate{}
	if set["first-name"] {
		upd.FirstName = firstName
	}
	if set["last-name"] {
		upd.LastName = lastName
	}
	if set["about"] {
		upd.About = about
	}
	prof, err := c.UpdateProfile(ctx, upd)
	if err != nil {
		return err
	}
	auditCLI(cfg, "settings-profile", "", "ok", "")
	printJSON(map[string]any{"ok": true, "profile": prof})
	return nil
}

// cmdSettingsUsername sets the account username. Usage:
// settings-username --username X (empty removes it)
func cmdSettingsUsername(args []string) error {
	fs := flag.NewFlagSet("settings-username", flag.ContinueOnError)
	username := fs.String("username", "", "new username (empty removes it)")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if !setFlags(fs)["username"] {
		return fmt.Errorf("settings-username: --username is required")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), oneShotTimeout)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	prof, err := c.UpdateUsername(ctx, *username)
	if err != nil {
		return err
	}
	auditCLI(cfg, "settings-username", "", "ok", *username)
	printJSON(map[string]any{"ok": true, "profile": prof})
	return nil
}

// parseIDList parses a comma-separated list of int64 IDs.
func parseIDList(s string) ([]int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	var out []int64
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid user ID %q", part)
		}
		out = append(out, n)
	}
	return out, nil
}

// cmdSettingsPrivacy sets one privacy key's rule. Usage:
// settings-privacy --key K --rule everybody|contacts|nobody [--allow 1,2] [--deny 3,4]
func cmdSettingsPrivacy(args []string) error {
	fs := flag.NewFlagSet("settings-privacy", flag.ContinueOnError)
	key := fs.String("key", "", "privacy key (see: settings)")
	rule := fs.String("rule", "", "everybody, contacts or nobody")
	allow := fs.String("allow", "", "comma-separated user IDs to allow")
	deny := fs.String("deny", "", "comma-separated user IDs to deny")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if strings.TrimSpace(*key) == "" || strings.TrimSpace(*rule) == "" {
		return fmt.Errorf("settings-privacy: --key and --rule are required")
	}
	allowIDs, err := parseIDList(*allow)
	if err != nil {
		return err
	}
	denyIDs, err := parseIDList(*deny)
	if err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), oneShotTimeout)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	updated, err := c.SetPrivacy(ctx, *key, *rule, allowIDs, denyIDs)
	if err != nil {
		return err
	}
	auditCLI(cfg, "settings-privacy", "", "ok", *key+"="+*rule)
	printJSON(map[string]any{"ok": true, "key": *key, "privacy": updated})
	return nil
}

// cmdSettingsNotify reads or updates notification settings. Usage:
// settings-notify [--chat X] [--show-previews true|false]
// [--silent true|false] [--mute-until N]
// With no value flags it only prints the current settings.
func cmdSettingsNotify(args []string) error {
	fs := flag.NewFlagSet("settings-notify", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat username, phone or numeric ID (empty = global)")
	showPreviews := fs.String("show-previews", "", "true or false")
	silent := fs.String("silent", "", "true or false")
	muteUntil := fs.Int("mute-until", 0, "unix time until which notifications are muted (0 = unmute)")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	set := setFlags(fs)
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), oneShotTimeout)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	if !set["show-previews"] && !set["silent"] && !set["mute-until"] {
		cur, err := c.GetNotify(ctx, *chat)
		if err != nil {
			return err
		}
		printJSON(map[string]any{"ok": true, "peer": *chat, "notify": cur})
		return nil
	}
	upd := client.NotifyUpdate{Peer: *chat}
	if set["show-previews"] {
		v, err := strconv.ParseBool(*showPreviews)
		if err != nil {
			return fmt.Errorf("--show-previews must be true or false")
		}
		upd.ShowPreviews = &v
	}
	if set["silent"] {
		v, err := strconv.ParseBool(*silent)
		if err != nil {
			return fmt.Errorf("--silent must be true or false")
		}
		upd.Silent = &v
	}
	if set["mute-until"] {
		upd.MuteUntil = muteUntil
	}
	updated, err := c.UpdateNotify(ctx, upd)
	if err != nil {
		return err
	}
	auditCLI(cfg, "settings-notify", *chat, "ok", "")
	printJSON(map[string]any{"ok": true, "peer": *chat, "notify": updated})
	return nil
}

// cmdSettingsBlock blocks a peer. Usage: settings-block --chat X
func cmdSettingsBlock(args []string) error {
	return cmdSettingsBlockUnblock(args, "settings-block", true)
}

// cmdSettingsUnblock unblocks a peer. Usage: settings-unblock --chat X
func cmdSettingsUnblock(args []string) error {
	return cmdSettingsBlockUnblock(args, "settings-unblock", false)
}

func cmdSettingsBlockUnblock(args []string, name string, block bool) error {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	chat := fs.String("chat", "", "chat username, phone, t.me link or numeric chat ID")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if strings.TrimSpace(*chat) == "" {
		return fmt.Errorf("%s: --chat is required", name)
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), oneShotTimeout)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := checkAllowedCLI(ctx, c, cfg, *chat); err != nil {
		auditCLI(cfg, name, *chat, "error: not in allowlist", "")
		return err
	}
	if block {
		ok, err := c.Block(ctx, *chat)
		if err != nil {
			return err
		}
		auditCLI(cfg, "settings-block", *chat, "ok", "")
		printJSON(map[string]any{"ok": true, "blocked": ok, "chat": *chat})
		return nil
	}
	ok, err := c.Unblock(ctx, *chat)
	if err != nil {
		return err
	}
	auditCLI(cfg, "settings-unblock", *chat, "ok", "")
	printJSON(map[string]any{"ok": true, "unblocked": ok, "chat": *chat})
	return nil
}

// cmdSettingsRevoke terminates a session by hash. Usage:
// settings-revoke --hash N
func cmdSettingsRevoke(args []string) error {
	fs := flag.NewFlagSet("settings-revoke", flag.ContinueOnError)
	hash := fs.Int64("hash", 0, "session hash from: settings")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if *hash == 0 {
		return fmt.Errorf("settings-revoke: --hash is required")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), oneShotTimeout)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	ok, err := c.RevokeSession(ctx, *hash)
	if err != nil {
		return err
	}
	auditCLI(cfg, "settings-revoke-session", "", "ok", fmt.Sprintf("hash=%d", *hash))
	printJSON(map[string]any{"ok": true, "revoked": ok, "hash": *hash})
	return nil
}

// cmdSettingsPhoto sets the profile photo. Usage:
// settings-photo --file /path/img.jpg
func cmdSettingsPhoto(args []string) error {
	fs := flag.NewFlagSet("settings-photo", flag.ContinueOnError)
	file := fs.String("file", "", "local image file to set as the profile photo")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if strings.TrimSpace(*file) == "" {
		return fmt.Errorf("settings-photo: --file is required")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	id, err := c.SetProfilePhoto(ctx, *file)
	if err != nil {
		return err
	}
	auditCLI(cfg, "settings-photo", "", "ok", *file)
	printJSON(map[string]any{"ok": true, "photo_id": id})
	return nil
}

// cmdSettingsPhotoDelete deletes the current profile photo.
func cmdSettingsPhotoDelete(args []string) error {
	fs := flag.NewFlagSet("settings-photo-delete", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), oneShotTimeout)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	id, err := c.DeleteProfilePhoto(ctx)
	if err != nil {
		return err
	}
	auditCLI(cfg, "settings-photo-delete", "", "ok", "")
	printJSON(map[string]any{"ok": true, "photo_id": id})
	return nil
}
