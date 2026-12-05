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
//	send      send a text message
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
	"strings"
	"syscall"
	"time"

	"github.com/gotd/td/tg"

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
	case "send":
		err = cmdSend(args)
	case "send-photo":
		err = cmdSendPhoto(args)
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
  read --chat X [--limit N]
                       read messages from a chat (JSON)
  send --chat X --text "..."
                       send a text message (JSON)
  send-photo --chat X --file /path/img.jpg [--caption "..."]
                       send a photo (JSON)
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

// openClient builds a one-shot client and starts it.
func openClient(ctx context.Context, cfg config.Config) (*client.Client, error) {
	storage, err := session.NewFileStorage(cfg.SessionPath)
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
	storage, err := session.NewFileStorage(cfg.SessionPath)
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
	msgs, err := c.History(ctx, *chat, *limit)
	if err != nil {
		return err
	}
	if msgs == nil {
		msgs = []client.Message{}
	}
	printJSON(map[string]any{"ok": true, "messages": msgs})
	return nil
}

// cmdSend sends a text message. Usage: send --chat X --text "..."
// or: send <chat> <text...>
func cmdSend(args []string) error {
	fs := flag.NewFlagSet("send", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat username, phone or t.me link")
	text := fs.String("text", "", "message text")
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
	id, err := c.Send(ctx, *chat, *text)
	if err != nil {
		return err
	}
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
	id, err := c.SendPhoto(ctx, *chat, *file, *caption)
	if err != nil {
		return err
	}
	printJSON(map[string]any{"ok": true, "message_id": id})
	return nil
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
