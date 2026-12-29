package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/dalroot/gramagent/internal/botconn"
	"github.com/dalroot/gramagent/internal/config"
)

// Bot-connector CLI. These commands talk to the running daemon's
// local API, because approval cards are decided live in Telegram
// while the daemon listens. Every sensitive step is an approval card
// for the user; nothing is created or connected without it.

// daemonAPI calls the local daemon API and returns the JSON body.
func daemonAPI(ctx context.Context, cfg config.Config, method, path string, payload any) (map[string]any, error) {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://"+cfg.APIAddr+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.APIToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("daemon API unreachable at %s (is `gramagent daemon` running?): %w", cfg.APIAddr, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("daemon API returned non-JSON (http %d)", resp.StatusCode)
	}
	if ok, _ := out["ok"].(bool); !ok {
		msg := "daemon API error"
		if e, isMap := out["error"].(map[string]any); isMap {
			if m, isStr := e["message"].(string); isStr && m != "" {
				msg = m
			}
		}
		return out, fmt.Errorf("%s", msg)
	}
	return out, nil
}

func promptLine(reader *bufio.Reader, label, fallback string) string {
	if fallback != "" {
		fmt.Fprintf(os.Stderr, "%s [%s]: ", label, fallback)
	} else {
		fmt.Fprintf(os.Stderr, "%s: ", label)
	}
	line, _ := reader.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return fallback
	}
	return line
}

// cmdBotSetup walks the user through connecting an existing bot or
// creating a new one. The agent proposes a name and username; the
// user may suggest their own. The daemon then sends an approval card
// and only proceeds after the user approves it in Telegram.
func cmdBotSetup(args []string) error {
	fs := flag.NewFlagSet("bot-setup", flag.ContinueOnError)
	mode := fs.String("mode", "", "connect (existing bot) or create (new bot via @BotFather)")
	name := fs.String("name", "", "proposed bot name")
	username := fs.String("username", "", "proposed bot username, ending in bot")
	agentName := fs.String("agent-name", "Agent", "agent name used to propose the bot name/username")
	tokenFile := fs.String("token-file", "", "secure file holding an existing bot token (connect mode)")
	owner := fs.Int64("owner-chat-id", 0, "owner Telegram user ID; only the owner may command and approve")
	chat := fs.String("chat", "", "approver/owner chat, e.g. @username (connect: resolved to the owner for the bot glass card; create: pre-bot reply card)")
	yes := fs.Bool("yes", false, "skip local prompts; the Telegram approval card is still required")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	reader := bufio.NewReader(os.Stdin)
	if *mode == "" && !*yes {
		*mode = promptLine(reader, "ربات موجود وصل شود یا ربات جدید ساخته شود؟ connect/create", "create")
	}
	if *mode != "connect" && *mode != "create" {
		return fmt.Errorf("bot-setup: --mode must be connect or create")
	}
	if *mode == "create" {
		if *name == "" {
			*name = *agentName + " Assistant"
		}
		if *username == "" {
			*username = botconn.SuggestUsername(*agentName)
		}
		if !*yes {
			fmt.Fprintf(os.Stderr, "پیشنهاد ایجنت: اسم «%s»، آیدی @%s — پیشنهاد خودت را بنویس یا خالی بگذار تا همین بماند.\n", *name, *username)
			*name = promptLine(reader, "اسم ربات", *name)
			*username = promptLine(reader, "آیدی ربات (با bot تمام شود)", *username)
		}
		*username = strings.TrimPrefix(strings.TrimSpace(*username), "@")
		if !botconn.ValidBotUsername(*username) {
			return fmt.Errorf("bot-setup: invalid bot username %q: 5-32 letters/digits/underscores, ending in bot", *username)
		}
	}
	if *owner == 0 && !*yes {
		line := promptLine(reader, "آیدی عددی مالک (owner chat id)", "")
		var parsed int64
		if _, err := fmt.Sscan(line, &parsed); err == nil {
			*owner = parsed
		}
	}
	if *owner == 0 && *mode == "create" {
		fmt.Fprintln(os.Stderr, "مالک با کد جفت‌سازی یک‌بارمصرف ثابت می‌شود؛ کد در خروجی می‌آید و باید در ربات ارسال شود.")
	}
	if *owner == 0 && *mode == "connect" {
		fmt.Fprintln(os.Stderr, "کارت تأیید شیشه‌ای از خود ربات برای مالک می‌رود؛ چت مالک را بده تا آیدی عددی‌اش خوانده شود.")
	}
	if *chat == "" && !*yes {
		*chat = promptLine(reader, "چت مالک/تأییدکننده (مثل @username)", "")
	}
	fmt.Fprintln(os.Stderr, "کارت تأیید در تلگرام ارسال می‌شود؛ بدون تأیید تو هیچ ربات ساخته یا وصل نمی‌شود…")
	ctx, cancel := context.WithTimeout(context.Background(), 115*time.Second)
	defer cancel()
	out, err := daemonAPI(ctx, cfg, http.MethodPost, "/bot/setup", map[string]any{
		"mode":          *mode,
		"name":          *name,
		"username":      *username,
		"token_file":    *tokenFile,
		"owner_chat_id": *owner,
		"chat":          *chat,
	})
	if err != nil {
		return fmt.Errorf("bot-setup: %w", err)
	}
	printJSON(out)
	return nil
}

// cmdBotStatus prints the connected bot state (never the token).
func cmdBotStatus(args []string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := daemonAPI(ctx, cfg, http.MethodGet, "/bot/status", nil)
	if err != nil {
		return err
	}
	printJSON(out)
	return nil
}

// cmdBotApproveRequest sends an approval card and optionally waits
// for the user's decision.
func cmdBotApproveRequest(args []string) error {
	fs := flag.NewFlagSet("bot-approve-request", flag.ContinueOnError)
	title := fs.String("title", "", "approval card title")
	details := fs.String("details", "", "approval card details")
	destination := fs.String("destination", "", "exact destination of the work, e.g. a site host")
	chat := fs.String("chat", "", "approver chat, only needed before a bot is connected")
	wait := fs.Int("wait", 0, "seconds to wait for the decision (0 = return immediately)")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*title) == "" {
		return fmt.Errorf("bot-approve-request: --title is required")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*wait+30)*time.Second)
	defer cancel()
	out, err := daemonAPI(ctx, cfg, http.MethodPost, "/bot/approvals", map[string]any{
		"title":       *title,
		"details":     *details,
		"destination": *destination,
		"chat":        *chat,
	})
	if err != nil {
		return err
	}
	if *wait > 0 {
		approval, _ := out["approval"].(map[string]any)
		id, _ := approval["id"].(string)
		if id != "" {
			waited, err := daemonAPI(ctx, cfg, http.MethodGet, fmt.Sprintf("/bot/approvals/%s?wait=%d", id, *wait), nil)
			if err != nil {
				return err
			}
			printJSON(waited)
			return nil
		}
	}
	printJSON(out)
	return nil
}

// cmdBotSend sends a message to the owner through the bot.
func cmdBotSend(args []string) error {
	fs := flag.NewFlagSet("bot-send", flag.ContinueOnError)
	text := fs.String("text", "", "message text for the owner")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*text) == "" {
		return fmt.Errorf("bot-send: --text is required")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := daemonAPI(ctx, cfg, http.MethodPost, "/bot/send", map[string]any{"text": *text})
	if err != nil {
		return err
	}
	printJSON(out)
	return nil
}

// The bot is the agent's full control panel in Telegram, not only an
// approval surface: chat, media, tasks, notifications and settings
// all flow through these commands and the daemon API behind them.

// cmdBotListen long-polls owner events from the bot (chat, media,
// button clicks, task actions).
func cmdBotListen(args []string) error {
	fs := flag.NewFlagSet("bot-listen", flag.ContinueOnError)
	wait := fs.Int("wait", 25, "seconds to long-poll for owner events")
	after := fs.Int64("after", 0, "event cursor: only events after this id")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*wait+15)*time.Second)
	defer cancel()
	out, err := daemonAPI(ctx, cfg, http.MethodGet, fmt.Sprintf("/bot/messages?wait=%d&after=%d", *wait, *after), nil)
	if err != nil {
		return fmt.Errorf("bot-listen: %w", err)
	}
	printJSON(out)
	return nil
}

// cmdBotReply replies to the owner in the bot chat.
func cmdBotReply(args []string) error {
	fs := flag.NewFlagSet("bot-reply", flag.ContinueOnError)
	text := fs.String("text", "", "reply text for the owner")
	replyTo := fs.Int("reply-to", 0, "message id to reply to (optional)")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*text) == "" {
		return fmt.Errorf("bot-reply: --text is required")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := daemonAPI(ctx, cfg, http.MethodPost, "/bot/reply", map[string]any{"text": *text, "reply_to": *replyTo})
	if err != nil {
		return fmt.Errorf("bot-reply: %w", err)
	}
	printJSON(out)
	return nil
}

// cmdBotTyping shows "typing…" in the bot chat.
func cmdBotTyping(args []string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := daemonAPI(ctx, cfg, http.MethodPost, "/bot/typing", map[string]any{})
	if err != nil {
		return fmt.Errorf("bot-typing: %w", err)
	}
	printJSON(out)
	return nil
}

// cmdBotMedia sends a local photo/video/voice/file to the owner.
func cmdBotMedia(args []string) error {
	fs := flag.NewFlagSet("bot-media", flag.ContinueOnError)
	file := fs.String("file", "", "local media file (inside the allowed directories)")
	caption := fs.String("caption", "", "optional caption")
	kind := fs.String("kind", "", "photo|video|voice|audio|document|sticker (default: by extension)")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*file) == "" {
		return fmt.Errorf("bot-media: --file is required")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 115*time.Second)
	defer cancel()
	out, err := daemonAPI(ctx, cfg, http.MethodPost, "/bot/media", map[string]any{"path": *file, "caption": *caption, "kind": *kind})
	if err != nil {
		return fmt.Errorf("bot-media: %w", err)
	}
	printJSON(out)
	return nil
}

// cmdBotTaskAdd registers an agent task in the owner's panel.
func cmdBotTaskAdd(args []string) error {
	fs := flag.NewFlagSet("bot-task-add", flag.ContinueOnError)
	title := fs.String("title", "", "task title shown in the bot panel")
	status := fs.String("status", "running", "pending|running|paused|cancelled|done|failed")
	detail := fs.String("detail", "", "optional task detail")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*title) == "" {
		return fmt.Errorf("bot-task-add: --title is required")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := daemonAPI(ctx, cfg, http.MethodPost, "/bot/tasks", map[string]any{"title": *title, "status": *status, "detail": *detail})
	if err != nil {
		return fmt.Errorf("bot-task-add: %w", err)
	}
	printJSON(out)
	return nil
}

// cmdBotTaskList lists the panel tasks.
func cmdBotTaskList(args []string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := daemonAPI(ctx, cfg, http.MethodGet, "/bot/tasks", nil)
	if err != nil {
		return fmt.Errorf("bot-task-list: %w", err)
	}
	printJSON(out)
	return nil
}

// cmdBotNotify sends a result/news notification to the owner. It is
// suppressed when the owner turned notifications off, unless --urgent.
func cmdBotNotify(args []string) error {
	fs := flag.NewFlagSet("bot-notify", flag.ContinueOnError)
	text := fs.String("text", "", "notification text")
	urgent := fs.Bool("urgent", false, "send even when notifications are off")
	ack := fs.Bool("ack", false, "add a «دیدم» button; the click arrives as an event")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*text) == "" {
		return fmt.Errorf("bot-notify: --text is required")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	payload := map[string]any{"text": *text, "urgent": *urgent}
	if *ack {
		payload["buttons"] = []map[string]any{{"text": "دیدم", "action": "ack"}}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := daemonAPI(ctx, cfg, http.MethodPost, "/bot/notify", payload)
	if err != nil {
		return fmt.Errorf("bot-notify: %w", err)
	}
	printJSON(out)
	return nil
}
