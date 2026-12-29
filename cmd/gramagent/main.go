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
//	click     press an inline callback button on a bot message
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
	case "bot-setup":
		err = cmdBotSetup(args)
	case "bot-status":
		err = cmdBotStatus(args)
	case "bot-approve-request":
		err = cmdBotApproveRequest(args)
	case "bot-send":
		err = cmdBotSend(args)
	case "bot-listen":
		err = cmdBotListen(args)
	case "bot-reply":
		err = cmdBotReply(args)
	case "bot-typing":
		err = cmdBotTyping(args)
	case "bot-media":
		err = cmdBotMedia(args)
	case "bot-task-add":
		err = cmdBotTaskAdd(args)
	case "bot-task-list":
		err = cmdBotTaskList(args)
	case "bot-notify":
		err = cmdBotNotify(args)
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
	case "edit":
		err = cmdEdit(os.Args[2:])
	case "send":
		err = cmdSend(args)
	case "send-photo":
		err = cmdSendPhoto(args)
	case "send-video":
		err = cmdSendVideo(args)
	case "send-file":
		err = cmdSendFile(args)
	case "create-sticker-pack":
		err = cmdCreateStickerPack(args)
	case "send-voice":
		err = cmdSendVoice(args)
	case "click":
		err = cmdClick(args)
	case "join":
		err = cmdJoin(args)
	case "join-public":
		err = cmdJoinPublic(args)
	case "create-channel":
		err = cmdCreateChannel(args)
	case "create-group":
		err = cmdCreateGroup(args)
	case "channel-photo":
		err = cmdChannelPhoto(args)
	case "invite-to-channel":
		err = cmdInviteToChannel(args)
	case "invite-link":
		err = cmdInviteLink(args)
	case "pin":
		err = cmdPin(args)
	case "check-usernames":
		err = cmdCheckUsernames(args)
	case "channel-username":
		err = cmdChannelUsername(args)
	case "clean-old-photos":
		err = cmdCleanOldPhotos(args)
	case "archive":
		err = cmdArchive(args)
	case "hide-members":
		err = cmdHideMembers(args)
	case "channel-about":
		err = cmdChannelAbout(args)
	case "promote":
		err = cmdPromote(args)
	case "admins":
		err = cmdAdmins(args)
	case "demote":
		err = cmdDemote(args)
	case "restrict-admin":
		err = cmdRestrictAdmin(args)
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
	case "business":
		err = cmdBusiness(args)
	case "business-timezones":
		err = cmdBusinessTimezones(args)
	case "business-hours":
		err = cmdBusinessHours(args)
	case "business-location":
		err = cmdBusinessLocation(args)
	case "business-greeting":
		err = cmdBusinessGreeting(args)
	case "business-away":
		err = cmdBusinessAway(args)
	case "business-intro":
		err = cmdBusinessIntro(args)
	case "business-links":
		err = cmdBusinessLinks(args)
	case "business-link-create":
		err = cmdBusinessLinkCreate(args)
	case "business-link-edit":
		err = cmdBusinessLinkEdit(args)
	case "business-link-delete":
		err = cmdBusinessLinkDelete(args)
	case "business-link-resolve":
		err = cmdBusinessLinkResolve(args)
	case "business-bots":
		err = cmdBusinessBots(args)
	case "business-bot-connect":
		err = cmdBusinessBotConnect(args)
	case "business-bot-disconnect":
		err = cmdBusinessBotDisconnect(args)
	case "business-bot-pause":
		err = cmdBusinessBotPause(args)
	case "business-bot-disable-peer":
		err = cmdBusinessBotDisablePeer(args)
	case "business-bot-confirm":
		err = cmdBusinessBotConfirm(args)
	case "business-ads":
		err = cmdBusinessAds(args)
	case "business-folder-tags":
		err = cmdBusinessFolderTags(args)
	case "business-emoji-status":
		err = cmdBusinessEmojiStatus(args)
	case "quick-replies":
		err = cmdQuickReplies(args)
	case "quick-reply-messages":
		err = cmdQuickReplyMessages(args)
	case "quick-reply-add":
		err = cmdQuickReplyAdd(args)
	case "quick-reply-send":
		err = cmdQuickReplySend(args)
	case "quick-reply-edit":
		err = cmdQuickReplyEdit(args)
	case "quick-reply-delete-messages":
		err = cmdQuickReplyDeleteMessages(args)
	case "quick-reply-rename":
		err = cmdQuickReplyRename(args)
	case "quick-reply-reorder":
		err = cmdQuickReplyReorder(args)
	case "quick-reply-delete":
		err = cmdQuickReplyDelete(args)
	case "quick-reply-check":
		err = cmdQuickReplyCheck(args)
	case "events":
		err = cmdEvents(args)
	case "cleanup-joins":
		err = cmdCleanupJoins(args)
	case "delete-history":
		err = cmdDeleteHistory(args)
	case "delete-messages":
		err = cmdDeleteMessages(args)
	case "cleanup-deleted":
		err = cmdCleanupDeleted(args)
	case "cleanup-bots":
		err = cmdCleanupBots(args)
	case "folders":
		err = cmdFolders(args)
	case "folder-create":
		err = cmdFolderCreate(args)
	case "folder-add":
		err = cmdFolderPeers(args, true)
	case "folder-remove":
		err = cmdFolderPeers(args, false)
	case "folder-delete":
		err = cmdFolderDelete(args)
	case "folders-suggested":
		err = cmdFoldersSuggested(args)
	case "channels-audit":
		err = cmdChannelsAudit(args)
	case "leave-channels":
		err = cmdLeaveChannels(args)
	case "leave-channel":
		err = cmdLeaveChannel(args)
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
  bot-setup [--mode connect|create] [--name N] [--username U]
            [--agent-name A] [--token-file F] [--owner-chat-id ID]
            [--chat @user] [--yes]
                       connect an existing bot or create one via
                       @BotFather; the agent proposes name/username,
                       you may suggest your own, and an approval card
                       in Telegram gates every step (JSON)
  bot-status           connected bot state, never the token (JSON)
  bot-approve-request --title T [--details D] [--destination X]
            [--chat @user] [--wait seconds]
                       send an approval card (glass buttons in the
                       bot, reply card before setup) (JSON)
  bot-send --text "..."
                       message the owner through the bot (JSON)
  bot-listen [--wait seconds] [--after id]
                       long-poll owner events from the bot panel:
                       chat, media, button clicks, task actions (JSON)
  bot-reply --text "..." [--reply-to id]
                       reply to the owner in the bot chat (JSON)
  bot-typing           show "typing…" in the bot chat (JSON)
  bot-media --file path [--caption "..."] [--kind photo|video|voice|audio|document]
                       send media to the owner through the bot (JSON)
  bot-task-add --title T [--status running] [--detail D]
                       register a task in the owner's bot panel;
                       the owner can pause/resume/cancel it (JSON)
  bot-task-list        list panel tasks (JSON)
  bot-notify --text "..." [--urgent] [--ack]
                       notify the owner (suppressed when notifications
                       are off, unless --urgent) (JSON)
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
  send-file --chat X --file /path/file.zip [--caption "..."]
                       send a file as a document, original bytes (JSON)
  create-sticker-pack --title T --short-name S --manifest pack.json [--send-to me]
                       create a sticker pack from a JSON manifest of
                       {name,file,emoji} items; optionally send every
                       sticker to a chat (JSON)
  send-voice --chat X --file /path/voice.ogg [--caption "..."]
                       send a voice message (JSON)
  click --chat X --message-id N (--data-base64 B | --data-text T)
                       press an inline callback button on a bot message (JSON)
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
  business             Telegram Business snapshot (JSON)
  business-timezones   list timezones for opening hours (JSON)
  business-hours --timezone ID --spec "mon 09:00-18:00,..." | --clear
                       set or remove opening hours (JSON)
  business-location --address X [--lat N --long N] | --clear
                       set or remove the business location (JSON)
  business-greeting --shortcut-id N [--no-activity-days N]
                       [--existing-chats] [--new-chats] [--contacts]
                       [--non-contacts] [--exclude-selected] [--users 1,2]
                       | --clear
                       greeting automation (JSON)
  business-away --shortcut-id N --schedule always|outside_work_hours|custom
                       [--start UNIX --end UNIX] [--offline-only]
                       [recipient flags as above] | --clear
                       away automation (JSON)
  business-intro --title X --description Y
                       [--sticker-id N --sticker-hash N] | --clear
                       business introduction (JSON)
  business-links       list business chat links (JSON)
  business-link-create --message X [--title Y]
                       create a business chat link (JSON)
  business-link-edit --slug S --message X [--title Y]
                       edit a business chat link (JSON)
  business-link-delete --slug S
                       delete a business chat link (JSON)
  business-link-resolve --slug S
                       open a business chat link (JSON)
  business-bots        list connected business bots (JSON)
  business-bot-connect --bot @bot [--rights reply,read_messages|all]
                       [recipient flags] [--exclude-users 1,2]
                       connect a business bot / update its settings (JSON)
  business-bot-disconnect --bot @bot
                       disconnect a business bot (JSON)
  business-bot-pause --chat X [--resume]
                       pause or resume bot handling for a chat (JSON)
  business-bot-disable-peer --chat X
                       disconnect a chat from business bots (JSON)
  business-bot-confirm --bot @bot
                       confirm a bot connection request (JSON)
  business-ads --enabled true|false
                       sponsored-messages toggle (JSON)
  business-folder-tags --enabled true|false
                       folder tags toggle (JSON)
  business-emoji-status --document-id N | --clear
                       custom emoji status (JSON)
  quick-replies        list quick-reply shortcuts (JSON)
  quick-reply-messages --shortcut-id N
                       messages stored in a shortcut (JSON)
  quick-reply-add (--shortcut NAME | --shortcut-id N) --text "..."
                       add a text message to a shortcut (JSON)
  quick-reply-send --chat X --shortcut-id N [--ids 1,2]
                       send a shortcut to a chat (JSON)
  quick-reply-edit --shortcut-id N --id N --text "..."
                       edit a shortcut message (JSON)
  quick-reply-delete-messages --shortcut-id N --ids 1,2
                       delete shortcut messages (JSON)
  quick-reply-rename --shortcut-id N --name X
                       rename a shortcut (JSON)
  quick-reply-reorder --order 1,2,3
                       reorder shortcuts (JSON)
  quick-reply-delete --shortcut-id N
                       delete a shortcut (JSON)
  quick-reply-check --name X
                       check a shortcut name (JSON)
  events [--limit N]   show recent real-time events (JSON)
  cleanup-joins [--dry-run] [--limit N] [--delay-ms N]
                       delete "contact joined Telegram" dialogs:
                       verify each history, delete join-only
                       dialogs whole and join messages elsewhere,
                       spaced and resumable (JSON report)
  delete-history --chat X [--revoke]
                       delete a chat's whole history and dialog (JSON)
  delete-messages --chat X --ids 1,2 [--revoke]
                       delete messages by ID (JSON)
  cleanup-deleted [--dry-run] [--limit N] [--delay-ms N]
                       remove dialogs with deleted accounts;
                       each is re-verified before removal (JSON)
  cleanup-bots [--dry-run] [--limit N] [--delay-ms N]
                       [--exclude id,id]
                       block bots so they cannot message, then
                       delete their dialogs (JSON report)
  folders              list chat folders (JSON)
  folder-create --title X [--chats id,id] [--emoticon E]
                       [--groups] [--broadcasts] [--bots]
                       [--contacts] [--non-contacts]
                       [--exclude-muted] [--exclude-read]
                       [--exclude-archived]
                       create a chat folder (JSON)
  folder-add --id N --chats id,id
                       add chats to a folder (JSON)
  folder-remove --id N --chats id,id
                       remove chats from a folder (JSON)
  folder-delete --id N delete a folder, chats stay (JSON)
  folders-suggested    Telegram's suggested folders (JSON)
  channels-audit       list channels/groups with the account's
                       verified role in each (JSON)
  leave-channels [--dry-run] [--limit N] [--delay-ms N]
                       [--include-admin] [--include-private]
                       [--include-groups]
                       leave channels the account does not own;
                       owned channels are never left (JSON report)
  leave-channel --chat X
                       leave one channel or group (JSON)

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

// cmdCleanupJoins deletes "contact joined Telegram" clutter. It
// scans every dialog, verifies each candidate history without
// marking it read, then deletes calmly with spacing. Progress lines
// go to stderr; the JSON report goes to stdout.
func cmdCleanupJoins(args []string) error {
	fs := flag.NewFlagSet("cleanup-joins", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "scan and verify only, delete nothing")
	limit := fs.Int("limit", 0, "max dialogs to delete (0 = all)")
	delayMs := fs.Int("delay-ms", 2500, "pause between dialogs in milliseconds")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	allowlist, err := config.LoadAllowlist(cfg.AllowlistPath)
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
	report, err := c.CleanupJoins(ctx, client.JoinCleanupOptions{
		DryRun: *dryRun,
		Limit:  *limit,
		Delay:  time.Duration(*delayMs) * time.Millisecond,
		Allow: func(id int64) bool {
			return allowlist.Allows(id, strconv.FormatInt(id, 10))
		},
		Progress: func(line string) {
			fmt.Fprintln(os.Stderr, "cleanup-joins:", line)
		},
	})
	for _, item := range report.Items {
		if item.Mode == "delete_history" || item.Mode == "delete_messages" {
			auditCLI(cfg, "cleanup-joins", strconv.FormatInt(item.ChatID, 10), "ok",
				fmt.Sprintf("mode=%s join=%d total=%d", item.Mode, item.JoinMessages, item.TotalMessages))
		}
	}
	printJSON(map[string]any{"ok": err == nil, "report": report})
	return err
}

// cmdDeleteHistory deletes a chat's whole history and dialog.
func cmdDeleteHistory(args []string) error {
	fs := flag.NewFlagSet("delete-history", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat username, phone, t.me link or numeric chat ID")
	revoke := fs.Bool("revoke", false, "delete for all participants where Telegram allows it")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*chat) == "" {
		return fmt.Errorf("delete-history: --chat is required")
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
	if err := c.DeleteHistory(ctx, *chat, *revoke); err != nil {
		auditCLI(cfg, "delete-history", *chat, "error", err.Error())
		return err
	}
	auditCLI(cfg, "delete-history", *chat, "ok", fmt.Sprintf("revoke=%v", *revoke))
	printJSON(map[string]any{"ok": true, "chat": *chat, "deleted_history": true})
	return nil
}

// cmdDeleteMessages deletes messages by ID.
func cmdDeleteMessages(args []string) error {
	fs := flag.NewFlagSet("delete-messages", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat username, phone, t.me link or numeric chat ID")
	idsFlag := fs.String("ids", "", "comma-separated message IDs")
	revoke := fs.Bool("revoke", false, "delete for all participants where Telegram allows it")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*chat) == "" {
		return fmt.Errorf("delete-messages: --chat is required")
	}
	var ids []int
	for _, part := range strings.Split(*idsFlag, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return fmt.Errorf("delete-messages: invalid message ID %q", part)
		}
		ids = append(ids, n)
	}
	if len(ids) == 0 {
		return fmt.Errorf("delete-messages: --ids is required")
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
	if err := c.DeleteMessages(ctx, *chat, ids, *revoke); err != nil {
		auditCLI(cfg, "delete-messages", *chat, "error", err.Error())
		return err
	}
	auditCLI(cfg, "delete-messages", *chat, "ok", fmt.Sprintf("ids=%v revoke=%v", ids, *revoke))
	printJSON(map[string]any{"ok": true, "chat": *chat, "deleted_ids": ids})
	return nil
}

// cmdCleanupDeleted removes dialogs with deleted accounts.
func cmdCleanupDeleted(args []string) error {
	fs := flag.NewFlagSet("cleanup-deleted", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "scan and plan only, delete nothing")
	limit := fs.Int("limit", 0, "max dialogs to delete (0 = all)")
	delayMs := fs.Int("delay-ms", 2500, "pause between dialogs in milliseconds")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	allowlist, err := config.LoadAllowlist(cfg.AllowlistPath)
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
	report, err := c.CleanupDeletedAccounts(ctx, client.DeletedCleanupOptions{
		DryRun: *dryRun,
		Limit:  *limit,
		Delay:  time.Duration(*delayMs) * time.Millisecond,
		Allow: func(id int64) bool {
			return allowlist.Allows(id, strconv.FormatInt(id, 10))
		},
		Progress: func(line string) {
			fmt.Fprintln(os.Stderr, "cleanup-deleted:", line)
		},
	})
	for _, item := range report.Items {
		if item.Mode == "deleted" {
			auditCLI(cfg, "cleanup-deleted", strconv.FormatInt(item.ChatID, 10), "ok", "deleted account dialog removed")
		}
	}
	printJSON(map[string]any{"ok": err == nil, "report": report})
	return err
}

// cmdCleanupBots blocks bots and deletes their dialogs.
func cmdCleanupBots(args []string) error {
	fs := flag.NewFlagSet("cleanup-bots", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "scan and plan only, stop nothing")
	limit := fs.Int("limit", 0, "max bots to stop (0 = all)")
	delayMs := fs.Int("delay-ms", 2500, "pause between bots in milliseconds")
	excludeFlag := fs.String("exclude", "", "comma-separated bot IDs to never stop")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	excludeIDs := map[int64]bool{}
	for _, part := range strings.Split(*excludeFlag, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			return fmt.Errorf("cleanup-bots: invalid --exclude ID %q", part)
		}
		excludeIDs[n] = true
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	allowlist, err := config.LoadAllowlist(cfg.AllowlistPath)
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
	report, err := c.CleanupBots(ctx, client.BotsCleanupOptions{
		DryRun:     *dryRun,
		Limit:      *limit,
		Delay:      time.Duration(*delayMs) * time.Millisecond,
		ExcludeIDs: excludeIDs,
		Allow: func(id int64) bool {
			return allowlist.Allows(id, strconv.FormatInt(id, 10))
		},
		Progress: func(line string) {
			fmt.Fprintln(os.Stderr, "cleanup-bots:", line)
		},
	})
	for _, item := range report.Items {
		if item.Mode == "stopped" {
			auditCLI(cfg, "cleanup-bots", strconv.FormatInt(item.ChatID, 10), "ok",
				fmt.Sprintf("blocked + dialog deleted title=%s", item.Title))
		}
	}
	printJSON(map[string]any{"ok": err == nil, "report": report})
	return err
}

// cmdFolders lists chat folders.
func cmdFolders(args []string) error {
	fs := flag.NewFlagSet("folders", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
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
	folders, tags, err := c.Folders(ctx)
	if err != nil {
		return err
	}
	printJSON(map[string]any{"ok": true, "tags_enabled": tags, "folders": folders})
	return nil
}

// cmdFolderCreate creates a chat folder.
func cmdFolderCreate(args []string) error {
	fs := flag.NewFlagSet("folder-create", flag.ContinueOnError)
	title := fs.String("title", "", "folder title (max 12 characters)")
	chatsFlag := fs.String("chats", "", "comma-separated chat IDs to include")
	emoticon := fs.String("emoticon", "", "folder icon emoji")
	groups := fs.Bool("groups", false, "include all groups")
	broadcasts := fs.Bool("broadcasts", false, "include all channels")
	bots := fs.Bool("bots", false, "include all bots")
	contacts := fs.Bool("contacts", false, "include all contacts")
	nonContacts := fs.Bool("non-contacts", false, "include all non-contacts")
	excludeMuted := fs.Bool("exclude-muted", false, "exclude muted chats")
	excludeRead := fs.Bool("exclude-read", false, "exclude read chats")
	excludeArchived := fs.Bool("exclude-archived", false, "exclude archived chats")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	chatIDs, err := parseIDList(*chatsFlag)
	if err != nil {
		return fmt.Errorf("folder-create: %w", err)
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
	folder, err := c.CreateFolder(ctx, *title, *emoticon, chatIDs, client.FolderFlags{
		Contacts: *contacts, NonContacts: *nonContacts, Groups: *groups,
		Broadcasts: *broadcasts, Bots: *bots, ExcludeMuted: *excludeMuted,
		ExcludeRead: *excludeRead, ExcludeArchived: *excludeArchived,
	})
	if err != nil {
		auditCLI(cfg, "folder-create", *title, "error", err.Error())
		return err
	}
	auditCLI(cfg, "folder-create", *title, "ok", fmt.Sprintf("id=%d chats=%d", folder.ID, len(folder.Included)))
	printJSON(map[string]any{"ok": true, "folder": folder})
	return nil
}

// cmdFolderPeers adds or removes chats in a folder.
func cmdFolderPeers(args []string, add bool) error {
	name := "folder-remove"
	if add {
		name = "folder-add"
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	id := fs.Int("id", 0, "folder ID")
	chatsFlag := fs.String("chats", "", "comma-separated chat IDs")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *id <= 0 {
		return fmt.Errorf("%s: --id is required", name)
	}
	chatIDs, err := parseIDList(*chatsFlag)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if len(chatIDs) == 0 {
		return fmt.Errorf("%s: --chats is required", name)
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
	var folder client.FolderInfo
	if add {
		folder, err = c.SetFolderPeers(ctx, *id, chatIDs, nil)
	} else {
		folder, err = c.SetFolderPeers(ctx, *id, nil, chatIDs)
	}
	if err != nil {
		auditCLI(cfg, name, strconv.Itoa(*id), "error", err.Error())
		return err
	}
	auditCLI(cfg, name, strconv.Itoa(*id), "ok", fmt.Sprintf("chats=%d", len(folder.Included)))
	printJSON(map[string]any{"ok": true, "folder": folder})
	return nil
}

// cmdFolderDelete deletes a chat folder.
func cmdFolderDelete(args []string) error {
	fs := flag.NewFlagSet("folder-delete", flag.ContinueOnError)
	id := fs.Int("id", 0, "folder ID")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *id <= 0 {
		return fmt.Errorf("folder-delete: --id is required")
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
	if err := c.DeleteFolder(ctx, *id); err != nil {
		auditCLI(cfg, "folder-delete", strconv.Itoa(*id), "error", err.Error())
		return err
	}
	auditCLI(cfg, "folder-delete", strconv.Itoa(*id), "ok", "")
	printJSON(map[string]any{"ok": true, "deleted": *id})
	return nil
}

// cmdFoldersSuggested lists Telegram's suggested folders.
func cmdFoldersSuggested(args []string) error {
	fs := flag.NewFlagSet("folders-suggested", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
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
	suggested, err := c.SuggestedFolders(ctx)
	if err != nil {
		return err
	}
	printJSON(map[string]any{"ok": true, "suggested": suggested})
	return nil
}

// cmdChannelsAudit lists channels/groups with verified roles.
func cmdChannelsAudit(args []string) error {
	fs := flag.NewFlagSet("channels-audit", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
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
	channels, total, err := c.ChannelsAudit(ctx)
	if err != nil {
		return err
	}
	byRole := map[string]int{}
	byKind := map[string]int{}
	for _, ch := range channels {
		byRole[ch.Role]++
		byKind[ch.Kind]++
	}
	printJSON(map[string]any{
		"ok": true, "total_dialogs": total, "channels": channels,
		"by_role": byRole, "by_kind": byKind,
	})
	return nil
}

// cmdLeaveChannels leaves channels the account does not own.
func cmdLeaveChannels(args []string) error {
	fs := flag.NewFlagSet("leave-channels", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "audit and plan only, leave nothing")
	limit := fs.Int("limit", 0, "max channels to leave (0 = all in scope)")
	delayMs := fs.Int("delay-ms", 2500, "pause between channels in milliseconds")
	includeAdmin := fs.Bool("include-admin", false, "also leave channels where the account is admin")
	includePrivate := fs.Bool("include-private", false, "also leave private channels/groups")
	includeGroups := fs.Bool("include-groups", false, "also leave basic groups")
	excludeFlag := fs.String("exclude", "", "comma-separated chat IDs to never leave")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	excludeIDs := map[int64]bool{}
	for _, part := range strings.Split(*excludeFlag, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			return fmt.Errorf("leave-channels: invalid --exclude ID %q", part)
		}
		excludeIDs[n] = true
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	allowlist, err := config.LoadAllowlist(cfg.AllowlistPath)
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
	report, err := c.LeaveChannels(ctx, client.LeaveChannelsOptions{
		DryRun:         *dryRun,
		Limit:          *limit,
		Delay:          time.Duration(*delayMs) * time.Millisecond,
		IncludeAdmin:   *includeAdmin,
		IncludePrivate: *includePrivate,
		IncludeGroups:  *includeGroups,
		ExcludeIDs:     excludeIDs,
		Allow: func(id int64) bool {
			return allowlist.Allows(id, strconv.FormatInt(id, 10))
		},
		Progress: func(line string) {
			fmt.Fprintln(os.Stderr, "leave-channels:", line)
		},
	})
	for _, item := range report.Items {
		if item.Mode == "left" {
			auditCLI(cfg, "leave-channels", strconv.FormatInt(item.ChatID, 10), "ok",
				fmt.Sprintf("kind=%s role=%s title=%s", item.Kind, item.Role, item.Title))
		}
	}
	printJSON(map[string]any{"ok": err == nil, "report": report})
	return err
}

// cmdLeaveChannel leaves one channel or group.
func cmdLeaveChannel(args []string) error {
	fs := flag.NewFlagSet("leave-channel", flag.ContinueOnError)
	chat := fs.String("chat", "", "channel username, t.me link or numeric chat ID")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*chat) == "" {
		return fmt.Errorf("leave-channel: --chat is required")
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
	if err := c.LeaveChannel(ctx, *chat); err != nil {
		auditCLI(cfg, "leave-channel", *chat, "error", err.Error())
		return err
	}
	auditCLI(cfg, "leave-channel", *chat, "ok", "")
	printJSON(map[string]any{"ok": true, "chat": *chat, "left": true})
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
	textFile := fs.String("text-file", "", "read message text from this file instead of -text")
	rich := fs.Bool("rich", false, "parse markdown subset (```code blocks```, `code`, **bold**) into Telegram formatting")
	replyTo := fs.Int("reply-to", 0, "message ID to reply to (threaded reply)")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	rest := fs.Args()
	if *chat == "" && len(rest) >= 2 {
		*chat = rest[0]
		*text = strings.Join(rest[1:], " ")
	}
	if *textFile != "" {
		data, err := os.ReadFile(*textFile)
		if err != nil {
			return err
		}
		*text = string(data)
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
	var id int
	if *rich {
		id, err = c.SendRich(ctx, *chat, *text, *replyTo)
	} else {
		id, err = c.SendReply(ctx, *chat, *text, *replyTo)
	}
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

func cmdEdit(args []string) error {
	fs := flag.NewFlagSet("edit", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat username, phone or t.me link")
	msgID := fs.Int("message-id", 0, "message ID to edit")
	text := fs.String("text", "", "new message text")
	textFile := fs.String("text-file", "", "read message text from this file instead of -text")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if *textFile != "" {
		data, err := os.ReadFile(*textFile)
		if err != nil {
			return err
		}
		*text = string(data)
	}
	if strings.TrimSpace(*chat) == "" || *msgID == 0 || strings.TrimSpace(*text) == "" {
		return fmt.Errorf("edit: --chat, --message-id and --text are required")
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
		auditCLI(cfg, "edit", *chat, "error: not in allowlist", "")
		return err
	}
	if err := c.EditRich(ctx, *chat, *msgID, *text); err != nil {
		auditCLI(cfg, "edit", *chat, "error: "+err.Error(), "")
		return err
	}
	auditCLI(cfg, "edit", *chat, "ok", fmt.Sprintf("message_id=%d", *msgID))
	printJSON(map[string]any{"ok": true, "message_id": *msgID})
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

// cmdSendFile sends a file as a document, preserving the original
// bytes. Usage:
// send-file --chat X --file /path/file.zip [--caption "..."]
// The 10-minute timeout covers large uploads on slow links.
func cmdSendFile(args []string) error {
	fs := flag.NewFlagSet("send-file", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat username, phone, t.me link, numeric chat ID, or 'me' for Saved Messages")
	file := fs.String("file", "", "local file to send as a document")
	caption := fs.String("caption", "", "file caption")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if strings.TrimSpace(*chat) == "" || strings.TrimSpace(*file) == "" {
		return fmt.Errorf("send-file: --chat and --file are required")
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
		auditCLI(cfg, "send-file", *chat, "error: not in allowlist", *file)
		return err
	}
	id, err := c.SendFile(ctx, *chat, *file, *caption)
	if err != nil {
		auditCLI(cfg, "send-file", *chat, "error: "+err.Error(), *file)
		return err
	}
	auditCLI(cfg, "send-file", *chat, "ok", *file)
	printJSON(map[string]any{"ok": true, "message_id": id})
	return nil
}

// cmdCreateStickerPack creates a sticker set from a JSON manifest
// ([{"name":"wave","file":"/abs/jolly-wave.webm","emoji":"👋"}]) and
// optionally sends every sticker to a chat as a real sticker.
func cmdCreateStickerPack(args []string) error {
	fs := flag.NewFlagSet("create-sticker-pack", flag.ContinueOnError)
	title := fs.String("title", "", "sticker pack title")
	shortName := fs.String("short-name", "", "sticker pack short name (letters, digits, underscores)")
	manifest := fs.String("manifest", "", "JSON manifest file with name/file/emoji items")
	sendTo := fs.String("send-to", "", "chat to send every sticker to ('me' for Saved Messages)")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if strings.TrimSpace(*title) == "" || strings.TrimSpace(*shortName) == "" || strings.TrimSpace(*manifest) == "" {
		return fmt.Errorf("create-sticker-pack: --title, --short-name and --manifest are required")
	}
	raw, err := os.ReadFile(*manifest)
	if err != nil {
		return err
	}
	var items []client.StickerPackItem
	if err := json.Unmarshal(raw, &items); err != nil {
		return fmt.Errorf("parse manifest: %w", err)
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
	res, err := c.CreateStickerPack(ctx, *title, *shortName, items, *sendTo)
	if err != nil {
		auditCLI(cfg, "create-sticker-pack", *sendTo, "error: "+err.Error(), *shortName)
		return err
	}
	auditCLI(cfg, "create-sticker-pack", *sendTo, "ok", res.ShortName)
	printJSON(map[string]any{"ok": true, "result": res})
	return nil
}

// cmdSendVoice sends a voice message. Usage:
// send-voice --chat X --file /path/voice.ogg [--caption "..."]
// The file must be OGG/Opus, which is what Telegram voice messages use.
func cmdSendVoice(args []string) error {
	fs := flag.NewFlagSet("send-voice", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat username, phone, t.me link, numeric chat ID, or 'me' for Saved Messages")
	file := fs.String("file", "", "local OGG/Opus voice file to send")
	caption := fs.String("caption", "", "voice caption")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if strings.TrimSpace(*chat) == "" || strings.TrimSpace(*file) == "" {
		return fmt.Errorf("send-voice: --chat and --file are required")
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
		auditCLI(cfg, "send-voice", *chat, "error: not in allowlist", *file)
		return err
	}
	id, err := c.SendVoice(ctx, *chat, *file, *caption)
	if err != nil {
		auditCLI(cfg, "send-voice", *chat, "error: "+err.Error(), *file)
		return err
	}
	auditCLI(cfg, "send-voice", *chat, "ok", *file)
	printJSON(map[string]any{"ok": true, "message_id": id})
	return nil
}

// cmdClick presses an inline callback button on a bot message.
// Usage: click --chat X --message-id N (--data-base64 B | --data-text T)
// The data comes from a prior read/export: a button's data_base64
// (exact bytes) or, when printable, its data_text.
func cmdClick(args []string) error {
	fs := flag.NewFlagSet("click", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat username, phone, t.me link or numeric chat ID")
	messageID := fs.Int("message-id", 0, "ID of the message carrying the button")
	dataBase64 := fs.String("data-base64", "", "button callback data, base64 (from a read/export)")
	dataText := fs.String("data-text", "", "button callback data as plain text")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*chat) == "" || *messageID <= 0 {
		return fmt.Errorf("click: --chat and --message-id are required")
	}
	data, err := client.DecodeCallbackData(*dataBase64, *dataText)
	if err != nil {
		return fmt.Errorf("click: %w", err)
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
	detail := fmt.Sprintf("message_id=%d", *messageID)
	if err := checkAllowedCLI(ctx, c, cfg, *chat); err != nil {
		auditCLI(cfg, "click", *chat, "error: not in allowlist", detail)
		return err
	}
	ans, err := c.ClickCallback(ctx, *chat, *messageID, data)
	if err != nil {
		auditCLI(cfg, "click", *chat, "error: "+err.Error(), detail)
		return err
	}
	auditCLI(cfg, "click", *chat, "ok", detail)
	printJSON(map[string]any{"ok": true, "chat": *chat, "message_id": *messageID, "answer": ans})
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

// cmdJoinPublic joins a public channel/group by username.
// Usage: join-public <username|@username|t.me/username>
func cmdJoinPublic(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("join-public: a username is required (join-public <username>)")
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
	id, title, err := c.JoinPublic(ctx, args[0])
	if err != nil {
		auditCLI(cfg, "join-public", args[0], "error: "+err.Error(), "")
		return err
	}
	auditCLI(cfg, "join-public", strconv.FormatInt(id, 10), "ok", title)
	printJSON(map[string]any{"ok": true, "chat_id": id, "title": title})
	return nil
}

// cmdCreateChannel creates a broadcast channel.
// Usage: create-channel <title> [about]
func cmdCreateChannel(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("create-channel: a title is required (create-channel <title> [about])")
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
	about := ""
	if len(args) > 1 {
		about = args[1]
	}
	id, title, err := c.CreateChannel(ctx, args[0], about)
	if err != nil {
		auditCLI(cfg, "create-channel", args[0], "error: "+err.Error(), "")
		return err
	}
	auditCLI(cfg, "create-channel", strconv.FormatInt(id, 10), "ok", title)
	printJSON(map[string]any{"ok": true, "chat_id": id, "title": title})
	return nil
}

// cmdCreateGroup creates a private supergroup.
// Usage: create-group <title> [about]
func cmdCreateGroup(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("create-group: a title is required (create-group <title> [about])")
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
	about := ""
	if len(args) > 1 {
		about = args[1]
	}
	id, title, err := c.CreateGroup(ctx, args[0], about)
	if err != nil {
		auditCLI(cfg, "create-group", args[0], "error: "+err.Error(), "")
		return err
	}
	auditCLI(cfg, "create-group", strconv.FormatInt(id, 10), "ok", title)
	printJSON(map[string]any{"ok": true, "chat_id": id, "title": title})
	return nil
}

// cmdChannelPhoto sets a channel/group photo.
// Usage: channel-photo <chat> <file>
func cmdChannelPhoto(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("channel-photo: chat and file are required (channel-photo <chat> <file>)")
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
	if err := c.SetChannelPhoto(ctx, args[0], args[1]); err != nil {
		auditCLI(cfg, "channel-photo", args[0], "error: "+err.Error(), "")
		return err
	}
	auditCLI(cfg, "channel-photo", args[0], "ok", "")
	printJSON(map[string]any{"ok": true, "chat": args[0]})
	return nil
}

// cmdInviteToChannel adds users/bots to a channel/group.
// Usage: invite-to-channel <chat> <user> [user...]
func cmdInviteToChannel(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("invite-to-channel: chat and user are required (invite-to-channel <chat> <user>...)")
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
	if err := c.InviteToChannel(ctx, args[0], args[1:]); err != nil {
		auditCLI(cfg, "invite-to-channel", args[0], "error: "+err.Error(), "")
		return err
	}
	auditCLI(cfg, "invite-to-channel", args[0], "ok", "")
	printJSON(map[string]any{"ok": true, "chat": args[0], "users": args[1:]})
	return nil
}

// cmdInviteLink exports a private invite link.
// Usage: invite-link <chat> [title]
func cmdInviteLink(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("invite-link: a chat is required (invite-link <chat> [title])")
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
	title := ""
	if len(args) > 1 {
		title = args[1]
	}
	link, err := c.ExportInviteLink(ctx, args[0], title)
	if err != nil {
		auditCLI(cfg, "invite-link", args[0], "error: "+err.Error(), "")
		return err
	}
	auditCLI(cfg, "invite-link", args[0], "ok", "")
	printJSON(map[string]any{"ok": true, "chat": args[0], "link": link})
	return nil
}

// cmdPin pins a message.
// Usage: pin <chat> <message-id>
func cmdPin(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("pin: chat and message id are required (pin <chat> <message-id>)")
	}
	mid, err := strconv.Atoi(args[1])
	if err != nil {
		return fmt.Errorf("pin: bad message id %q", args[1])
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
	if err := c.PinMessage(ctx, args[0], mid); err != nil {
		auditCLI(cfg, "pin", args[0], "error: "+err.Error(), args[1])
		return err
	}
	auditCLI(cfg, "pin", args[0], "ok", args[1])
	printJSON(map[string]any{"ok": true, "chat": args[0], "message_id": mid})
	return nil
}

// cmdCheckUsernames reports taken/free for usernames, claiming nothing.
// Usage: check-usernames <name> [name...]
func cmdCheckUsernames(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("check-usernames: at least one username is required")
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
	results := make([]any, 0, len(args))
	for _, name := range args {
		results = append(results, c.CheckUsername(ctx, name))
	}
	printJSON(map[string]any{"ok": true, "results": results})
	return nil
}

// cmdChannelUsername claims a public username for a channel/group.
// Usage: channel-username <chat> <username>
func cmdChannelUsername(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("channel-username: chat and username are required")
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
	if err := c.SetChannelUsername(ctx, args[0], args[1]); err != nil {
		auditCLI(cfg, "channel-username", args[0], "error: "+err.Error(), args[1])
		return err
	}
	auditCLI(cfg, "channel-username", args[0], "ok", args[1])
	printJSON(map[string]any{"ok": true, "chat": args[0], "username": args[1]})
	return nil
}

// cmdPromote makes a user/bot an admin of a channel.
// Usage: promote <channel> <user>
func cmdPromote(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("promote: channel and user are required (promote <channel> <user>)")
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
	if err := c.PromoteAdmin(ctx, args[0], args[1]); err != nil {
		auditCLI(cfg, "promote", args[0], "error: "+err.Error(), args[1])
		return err
	}
	auditCLI(cfg, "promote", args[0], "ok", args[1])
	printJSON(map[string]any{"ok": true, "channel": args[0], "user": args[1]})
	return nil
}

// cmdAdmins lists a channel's administrators.
// Usage: admins <channel>
func cmdAdmins(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("admins: a channel is required (admins <channel>)")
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
	admins, err := c.ChannelAdmins(ctx, args[0])
	if err != nil {
		auditCLI(cfg, "admins", args[0], "error: "+err.Error(), "")
		return err
	}
	auditCLI(cfg, "admins", args[0], "ok", "")
	printJSON(map[string]any{"ok": true, "admins": admins})
	return nil
}

// cmdDemote removes a user's admin rights in a channel.
// Usage: demote <channel> <user>
func cmdDemote(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("demote: channel and user are required (demote <channel> <user>)")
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
	if err := c.DemoteAdmin(ctx, args[0], args[1]); err != nil {
		auditCLI(cfg, "demote", args[0], "error: "+err.Error(), args[1])
		return err
	}
	auditCLI(cfg, "demote", args[0], "ok", args[1])
	printJSON(map[string]any{"ok": true, "channel": args[0], "user": args[1]})
	return nil
}

// cmdRestrictAdmin sets a channel admin's rights with add-admins off.
// Usage: restrict-admin <channel> <user>
func cmdRestrictAdmin(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("restrict-admin: channel and user are required (restrict-admin <channel> <user>)")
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
	if err := c.SetAdminRights(ctx, args[0], args[1], false); err != nil {
		auditCLI(cfg, "restrict-admin", args[0], "error: "+err.Error(), args[1])
		return err
	}
	auditCLI(cfg, "restrict-admin", args[0], "ok", args[1])
	printJSON(map[string]any{"ok": true, "channel": args[0], "user": args[1]})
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

// --- Telegram Business commands ---

// recipientFlags carries the shared recipient-selection flags.
type recipientFlags struct {
	existing, newChats, contacts, nonContacts, excludeSelected *bool
	users, excludeUsers                                        *string
}

func addRecipientFlags(fs *flag.FlagSet, withExclude bool) *recipientFlags {
	rf := &recipientFlags{
		existing:        fs.Bool("existing-chats", false, "apply to existing chats"),
		newChats:        fs.Bool("new-chats", false, "apply to new chats"),
		contacts:        fs.Bool("contacts", false, "apply to contacts"),
		nonContacts:     fs.Bool("non-contacts", false, "apply to non-contacts"),
		excludeSelected: fs.Bool("exclude-selected", false, "treat --users as exclusions"),
		users:           fs.String("users", "", "comma-separated user IDs"),
	}
	if withExclude {
		rf.excludeUsers = fs.String("exclude-users", "", "comma-separated user IDs to exclude")
	}
	return rf
}

// recipients builds client.Recipients; with no category flag set it
// defaults to all chats (the Telegram client default).
func (rf *recipientFlags) recipients() (client.Recipients, error) {
	users, err := parseIDList(*rf.users)
	if err != nil {
		return client.Recipients{}, err
	}
	rec := client.Recipients{
		ExistingChats:   *rf.existing,
		NewChats:        *rf.newChats,
		Contacts:        *rf.contacts,
		NonContacts:     *rf.nonContacts,
		ExcludeSelected: *rf.excludeSelected,
		Users:           users,
	}
	if !rec.ExistingChats && !rec.NewChats && !rec.Contacts && !rec.NonContacts {
		rec.ExistingChats, rec.NewChats, rec.Contacts, rec.NonContacts = true, true, true, true
	}
	return rec, nil
}

func (rf *recipientFlags) botRecipients() (client.BotRecipients, error) {
	rec, err := rf.recipients()
	if err != nil {
		return client.BotRecipients{}, err
	}
	out := client.BotRecipients{Recipients: rec}
	if rf.excludeUsers != nil {
		exclude, err := parseIDList(*rf.excludeUsers)
		if err != nil {
			return client.BotRecipients{}, err
		}
		out.ExcludeUsers = exclude
	}
	return out, nil
}

// parseBoolFlag parses a required true|false flag value.
func parseBoolFlag(fs *flag.FlagSet, name, value string) (bool, error) {
	if !setFlags(fs)[name] {
		return false, fmt.Errorf("--%s true|false is required", name)
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("--%s must be true or false", name)
	}
}

func openBusinessClient() (config.Config, context.Context, context.CancelFunc, *client.Client, error) {
	cfg, err := loadConfig()
	if err != nil {
		return cfg, nil, nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), oneShotTimeout)
	c, err := openClient(ctx, cfg)
	if err != nil {
		cancel()
		return cfg, nil, nil, nil, err
	}
	return cfg, ctx, cancel, c, nil
}

// cmdBusiness prints the Telegram Business snapshot (JSON).
func cmdBusiness(args []string) error {
	fs := flag.NewFlagSet("business", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	_, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	biz, err := c.Business(ctx)
	if err != nil {
		return err
	}
	printJSON(map[string]any{"ok": true, "business": biz})
	return nil
}

// cmdBusinessTimezones lists timezones for opening hours (JSON).
func cmdBusinessTimezones(args []string) error {
	fs := flag.NewFlagSet("business-timezones", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	_, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	tzs, err := c.Timezones(ctx)
	if err != nil {
		return err
	}
	printJSON(map[string]any{"ok": true, "timezones": tzs})
	return nil
}

// cmdBusinessHours sets or clears opening hours. Usage:
// business-hours --timezone ID --spec "mon 09:00-18:00,..." | --clear
func cmdBusinessHours(args []string) error {
	fs := flag.NewFlagSet("business-hours", flag.ContinueOnError)
	timezone := fs.String("timezone", "", "timezone ID (see business-timezones)")
	spec := fs.String("spec", "", "opening-hours spec, e.g. \"mon 09:00-18:00, fri 22:00-sat 02:00\"")
	clear := fs.Bool("clear", false, "remove opening hours")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	if *clear {
		ok, err := c.ClearWorkHours(ctx)
		if err != nil {
			return err
		}
		auditCLI(cfg, "business-hours-clear", "", "ok", "")
		printJSON(map[string]any{"ok": ok, "cleared": true})
		return nil
	}
	intervals, err := client.ParseWorkHoursSpec(*spec)
	if err != nil {
		return err
	}
	hours, err := c.SetWorkHours(ctx, *timezone, intervals)
	if err != nil {
		return err
	}
	auditCLI(cfg, "business-hours", "", "ok", *timezone)
	printJSON(map[string]any{"ok": true, "work_hours": hours})
	return nil
}

// cmdBusinessLocation sets or clears the business location. Usage:
// business-location --address X [--lat N --long N] | --clear
func cmdBusinessLocation(args []string) error {
	fs := flag.NewFlagSet("business-location", flag.ContinueOnError)
	address := fs.String("address", "", "business address (max 96 chars)")
	lat := fs.Float64("lat", 0, "latitude")
	long := fs.Float64("long", 0, "longitude")
	clear := fs.Bool("clear", false, "remove the business location")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	if *clear {
		ok, err := c.ClearBusinessLocation(ctx)
		if err != nil {
			return err
		}
		auditCLI(cfg, "business-location-clear", "", "ok", "")
		printJSON(map[string]any{"ok": ok, "cleared": true})
		return nil
	}
	set := setFlags(fs)
	var latP, longP *float64
	if set["lat"] || set["long"] {
		if !set["lat"] || !set["long"] {
			return fmt.Errorf("business-location: --lat and --long must be set together")
		}
		latP, longP = lat, long
	}
	loc, err := c.SetBusinessLocation(ctx, *address, latP, longP)
	if err != nil {
		return err
	}
	auditCLI(cfg, "business-location", "", "ok", "")
	printJSON(map[string]any{"ok": true, "location": loc})
	return nil
}

// cmdBusinessGreeting configures the greeting automation. Usage:
// business-greeting --shortcut-id N [--no-activity-days N] [recipient flags] | --clear
func cmdBusinessGreeting(args []string) error {
	fs := flag.NewFlagSet("business-greeting", flag.ContinueOnError)
	shortcutID := fs.Int("shortcut-id", 0, "quick-reply shortcut ID to send")
	noActivity := fs.Int("no-activity-days", 0, "re-trigger after N days of inactivity")
	clear := fs.Bool("clear", false, "disable the greeting automation")
	rf := addRecipientFlags(fs, false)
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	if *clear {
		ok, err := c.ClearGreeting(ctx)
		if err != nil {
			return err
		}
		auditCLI(cfg, "business-greeting-clear", "", "ok", "")
		printJSON(map[string]any{"ok": ok, "cleared": true})
		return nil
	}
	rec, err := rf.recipients()
	if err != nil {
		return err
	}
	greeting, err := c.SetGreeting(ctx, *shortcutID, rec, *noActivity)
	if err != nil {
		return err
	}
	auditCLI(cfg, "business-greeting", "", "ok", "")
	printJSON(map[string]any{"ok": true, "greeting": greeting})
	return nil
}

// cmdBusinessAway configures the away automation. Usage:
// business-away --shortcut-id N --schedule always|outside_work_hours|custom
// [--start UNIX --end UNIX] [--offline-only] [recipient flags] | --clear
func cmdBusinessAway(args []string) error {
	fs := flag.NewFlagSet("business-away", flag.ContinueOnError)
	shortcutID := fs.Int("shortcut-id", 0, "quick-reply shortcut ID to send")
	schedule := fs.String("schedule", "", "always, outside_work_hours or custom")
	start := fs.Int64("start", 0, "custom schedule start (unix)")
	end := fs.Int64("end", 0, "custom schedule end (unix)")
	offlineOnly := fs.Bool("offline-only", false, "send only while offline")
	clear := fs.Bool("clear", false, "disable the away automation")
	rf := addRecipientFlags(fs, false)
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	if *clear {
		ok, err := c.ClearAway(ctx)
		if err != nil {
			return err
		}
		auditCLI(cfg, "business-away-clear", "", "ok", "")
		printJSON(map[string]any{"ok": ok, "cleared": true})
		return nil
	}
	rec, err := rf.recipients()
	if err != nil {
		return err
	}
	away, err := c.SetAway(ctx, *shortcutID, *schedule, *start, *end, *offlineOnly, rec)
	if err != nil {
		return err
	}
	auditCLI(cfg, "business-away", "", "ok", "")
	printJSON(map[string]any{"ok": true, "away": away})
	return nil
}

// cmdBusinessIntro sets or clears the business introduction. Usage:
// business-intro --title X --description Y [--sticker-id N --sticker-hash N] | --clear
func cmdBusinessIntro(args []string) error {
	fs := flag.NewFlagSet("business-intro", flag.ContinueOnError)
	title := fs.String("title", "", "intro title")
	description := fs.String("description", "", "intro description")
	stickerID := fs.Int64("sticker-id", 0, "sticker document ID")
	stickerHash := fs.Int64("sticker-hash", 0, "sticker document access hash")
	clear := fs.Bool("clear", false, "remove the custom intro")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	if *clear {
		ok, err := c.ClearIntro(ctx)
		if err != nil {
			return err
		}
		auditCLI(cfg, "business-intro-clear", "", "ok", "")
		printJSON(map[string]any{"ok": ok, "cleared": true})
		return nil
	}
	intro, err := c.SetIntro(ctx, *title, *description, *stickerID, *stickerHash)
	if err != nil {
		return err
	}
	auditCLI(cfg, "business-intro", "", "ok", "")
	printJSON(map[string]any{"ok": true, "intro": intro})
	return nil
}

// cmdBusinessLinks lists business chat links (JSON).
func cmdBusinessLinks(args []string) error {
	fs := flag.NewFlagSet("business-links", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	_, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	links, err := c.ChatLinks(ctx)
	if err != nil {
		return err
	}
	printJSON(map[string]any{"ok": true, "links": links})
	return nil
}

// cmdBusinessLinkCreate creates a business chat link. Usage:
// business-link-create --message X [--title Y]
func cmdBusinessLinkCreate(args []string) error {
	fs := flag.NewFlagSet("business-link-create", flag.ContinueOnError)
	message := fs.String("message", "", "message to pre-fill")
	title := fs.String("title", "", "link title (management label)")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	link, err := c.CreateChatLink(ctx, *message, *title)
	if err != nil {
		return err
	}
	auditCLI(cfg, "business-link-create", "", "ok", link.Slug)
	printJSON(map[string]any{"ok": true, "link": link})
	return nil
}

// cmdBusinessLinkEdit edits a business chat link. Usage:
// business-link-edit --slug S --message X [--title Y]
func cmdBusinessLinkEdit(args []string) error {
	fs := flag.NewFlagSet("business-link-edit", flag.ContinueOnError)
	slug := fs.String("slug", "", "link slug or full link")
	message := fs.String("message", "", "new pre-filled message")
	title := fs.String("title", "", "new link title")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	link, err := c.EditChatLink(ctx, *slug, *message, *title)
	if err != nil {
		return err
	}
	auditCLI(cfg, "business-link-edit", "", "ok", link.Slug)
	printJSON(map[string]any{"ok": true, "link": link})
	return nil
}

// cmdBusinessLinkDelete deletes a business chat link. Usage:
// business-link-delete --slug S
func cmdBusinessLinkDelete(args []string) error {
	fs := flag.NewFlagSet("business-link-delete", flag.ContinueOnError)
	slug := fs.String("slug", "", "link slug or full link")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	ok, err := c.DeleteChatLink(ctx, *slug)
	if err != nil {
		return err
	}
	auditCLI(cfg, "business-link-delete", "", "ok", *slug)
	printJSON(map[string]any{"ok": ok, "deleted": true})
	return nil
}

// cmdBusinessLinkResolve opens a business chat link. Usage:
// business-link-resolve --slug S
func cmdBusinessLinkResolve(args []string) error {
	fs := flag.NewFlagSet("business-link-resolve", flag.ContinueOnError)
	slug := fs.String("slug", "", "link slug or full link")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	_, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	resolved, err := c.ResolveChatLink(ctx, *slug)
	if err != nil {
		return err
	}
	printJSON(map[string]any{"ok": true, "resolved": resolved})
	return nil
}

// cmdBusinessBots lists connected business bots (JSON).
func cmdBusinessBots(args []string) error {
	fs := flag.NewFlagSet("business-bots", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	_, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	bots, err := c.ConnectedBots(ctx)
	if err != nil {
		return err
	}
	printJSON(map[string]any{"ok": true, "bots": bots})
	return nil
}

// cmdBusinessBotConnect connects a business bot. Usage:
// business-bot-connect --bot @bot [--rights reply,read_messages|all]
// [recipient flags] [--exclude-users 1,2]
func cmdBusinessBotConnect(args []string) error {
	fs := flag.NewFlagSet("business-bot-connect", flag.ContinueOnError)
	bot := fs.String("bot", "", "bot @username or ID")
	rightsSpec := fs.String("rights", "", "comma-separated rights, or \"all\"")
	rf := addRecipientFlags(fs, true)
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if strings.TrimSpace(*bot) == "" {
		return fmt.Errorf("business-bot-connect: --bot is required")
	}
	rights, err := client.ParseBotRights(*rightsSpec)
	if err != nil {
		return err
	}
	rec, err := rf.botRecipients()
	if err != nil {
		return err
	}
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	info, err := c.ConnectBot(ctx, *bot, rec, rights)
	if err != nil {
		return err
	}
	auditCLI(cfg, "business-bot-connect", "", "ok", *bot)
	printJSON(map[string]any{"ok": true, "bot": info})
	return nil
}

// cmdBusinessBotDisconnect disconnects a business bot. Usage:
// business-bot-disconnect --bot @bot
func cmdBusinessBotDisconnect(args []string) error {
	fs := flag.NewFlagSet("business-bot-disconnect", flag.ContinueOnError)
	bot := fs.String("bot", "", "bot @username or ID")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if strings.TrimSpace(*bot) == "" {
		return fmt.Errorf("business-bot-disconnect: --bot is required")
	}
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	ok, err := c.DisconnectBot(ctx, *bot)
	if err != nil {
		return err
	}
	auditCLI(cfg, "business-bot-disconnect", "", "ok", *bot)
	printJSON(map[string]any{"ok": ok, "disconnected": true})
	return nil
}

// cmdBusinessBotPause pauses/resumes bot handling for a chat. Usage:
// business-bot-pause --chat X [--resume]
func cmdBusinessBotPause(args []string) error {
	fs := flag.NewFlagSet("business-bot-pause", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat name, @username or ID")
	resume := fs.Bool("resume", false, "resume instead of pause")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if strings.TrimSpace(*chat) == "" {
		return fmt.Errorf("business-bot-pause: --chat is required")
	}
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	ok, err := c.SetBotPaused(ctx, *chat, !*resume)
	if err != nil {
		return err
	}
	auditCLI(cfg, "business-bot-pause", *chat, "ok", "")
	printJSON(map[string]any{"ok": ok, "paused": !*resume})
	return nil
}

// cmdBusinessBotDisablePeer disconnects a chat from business bots.
// Usage: business-bot-disable-peer --chat X
func cmdBusinessBotDisablePeer(args []string) error {
	fs := flag.NewFlagSet("business-bot-disable-peer", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat name, @username or ID")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if strings.TrimSpace(*chat) == "" {
		return fmt.Errorf("business-bot-disable-peer: --chat is required")
	}
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	ok, err := c.DisablePeerBot(ctx, *chat)
	if err != nil {
		return err
	}
	auditCLI(cfg, "business-bot-disable-peer", *chat, "ok", "")
	printJSON(map[string]any{"ok": ok, "disabled": true})
	return nil
}

// cmdBusinessBotConfirm confirms a bot connection request. Usage:
// business-bot-confirm --bot @bot
func cmdBusinessBotConfirm(args []string) error {
	fs := flag.NewFlagSet("business-bot-confirm", flag.ContinueOnError)
	bot := fs.String("bot", "", "bot @username or ID")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if strings.TrimSpace(*bot) == "" {
		return fmt.Errorf("business-bot-confirm: --bot is required")
	}
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	ok, err := c.ConfirmBotConnection(ctx, *bot)
	if err != nil {
		return err
	}
	auditCLI(cfg, "business-bot-confirm", "", "ok", *bot)
	printJSON(map[string]any{"ok": ok, "confirmed": true})
	return nil
}

// cmdBusinessAds toggles sponsored messages. Usage:
// business-ads --enabled true|false
func cmdBusinessAds(args []string) error {
	fs := flag.NewFlagSet("business-ads", flag.ContinueOnError)
	enabled := fs.String("enabled", "", "true or false")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	value, err := parseBoolFlag(fs, "enabled", *enabled)
	if err != nil {
		return err
	}
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	ok, err := c.SetSponsoredMessages(ctx, value)
	if err != nil {
		return err
	}
	auditCLI(cfg, "business-ads", "", "ok", "")
	printJSON(map[string]any{"ok": ok, "sponsored_enabled": value})
	return nil
}

// cmdBusinessFolderTags toggles folder tags. Usage:
// business-folder-tags --enabled true|false
func cmdBusinessFolderTags(args []string) error {
	fs := flag.NewFlagSet("business-folder-tags", flag.ContinueOnError)
	enabled := fs.String("enabled", "", "true or false")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	value, err := parseBoolFlag(fs, "enabled", *enabled)
	if err != nil {
		return err
	}
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	ok, err := c.SetFolderTags(ctx, value)
	if err != nil {
		return err
	}
	auditCLI(cfg, "business-folder-tags", "", "ok", "")
	printJSON(map[string]any{"ok": ok, "folder_tags": value})
	return nil
}

// cmdBusinessEmojiStatus sets or clears the emoji status. Usage:
// business-emoji-status --document-id N | --clear
func cmdBusinessEmojiStatus(args []string) error {
	fs := flag.NewFlagSet("business-emoji-status", flag.ContinueOnError)
	documentID := fs.Int64("document-id", 0, "custom emoji document ID")
	clear := fs.Bool("clear", false, "clear the emoji status")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if !*clear && *documentID == 0 {
		return fmt.Errorf("business-emoji-status: set --document-id or --clear")
	}
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	ok, err := c.SetEmojiStatus(ctx, *documentID)
	if err != nil {
		return err
	}
	auditCLI(cfg, "business-emoji-status", "", "ok", "")
	printJSON(map[string]any{"ok": ok, "document_id": *documentID})
	return nil
}

// cmdQuickReplies lists quick-reply shortcuts (JSON).
func cmdQuickReplies(args []string) error {
	fs := flag.NewFlagSet("quick-replies", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	_, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	replies, err := c.QuickReplies(ctx)
	if err != nil {
		return err
	}
	printJSON(map[string]any{"ok": true, "quick_replies": replies})
	return nil
}

// cmdQuickReplyMessages lists a shortcut's messages. Usage:
// quick-reply-messages --shortcut-id N
func cmdQuickReplyMessages(args []string) error {
	fs := flag.NewFlagSet("quick-reply-messages", flag.ContinueOnError)
	shortcutID := fs.Int("shortcut-id", 0, "shortcut ID")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	_, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	messages, err := c.QuickReplyMessages(ctx, *shortcutID)
	if err != nil {
		return err
	}
	printJSON(map[string]any{"ok": true, "messages": messages})
	return nil
}

// cmdQuickReplyAdd adds a text message to a shortcut. Usage:
// quick-reply-add (--shortcut NAME | --shortcut-id N) --text "..."
func cmdQuickReplyAdd(args []string) error {
	fs := flag.NewFlagSet("quick-reply-add", flag.ContinueOnError)
	shortcut := fs.String("shortcut", "", "shortcut name (creates it)")
	shortcutID := fs.Int("shortcut-id", 0, "existing shortcut ID")
	text := fs.String("text", "", "message text")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	id, msgID, err := c.AddQuickReplyMessage(ctx, *shortcut, *shortcutID, *text)
	if err != nil {
		return err
	}
	auditCLI(cfg, "quick-reply-add", "", "ok", "")
	printJSON(map[string]any{"ok": true, "shortcut_id": id, "message_id": msgID})
	return nil
}

// cmdQuickReplySend sends a shortcut to a chat. Usage:
// quick-reply-send --chat X --shortcut-id N [--ids 1,2]
func cmdQuickReplySend(args []string) error {
	fs := flag.NewFlagSet("quick-reply-send", flag.ContinueOnError)
	chat := fs.String("chat", "", "chat name, @username or ID")
	shortcutID := fs.Int("shortcut-id", 0, "shortcut ID")
	idsSpec := fs.String("ids", "", "comma-separated message IDs (empty = all)")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	if strings.TrimSpace(*chat) == "" {
		return fmt.Errorf("quick-reply-send: --chat is required")
	}
	ids, err := parseIntList(*idsSpec)
	if err != nil {
		return err
	}
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	sent, err := c.SendQuickReply(ctx, *chat, *shortcutID, ids)
	if err != nil {
		return err
	}
	auditCLI(cfg, "quick-reply-send", *chat, "ok", "")
	printJSON(map[string]any{"ok": true, "sent": sent})
	return nil
}

// cmdQuickReplyEdit edits a shortcut message. Usage:
// quick-reply-edit --shortcut-id N --id N --text "..."
func cmdQuickReplyEdit(args []string) error {
	fs := flag.NewFlagSet("quick-reply-edit", flag.ContinueOnError)
	shortcutID := fs.Int("shortcut-id", 0, "shortcut ID")
	id := fs.Int("id", 0, "message ID")
	text := fs.String("text", "", "new message text")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	ok, err := c.EditQuickReplyMessage(ctx, *shortcutID, *id, *text)
	if err != nil {
		return err
	}
	auditCLI(cfg, "quick-reply-edit", "", "ok", "")
	printJSON(map[string]any{"ok": ok, "edited": true})
	return nil
}

// cmdQuickReplyDeleteMessages deletes shortcut messages. Usage:
// quick-reply-delete-messages --shortcut-id N --ids 1,2
func cmdQuickReplyDeleteMessages(args []string) error {
	fs := flag.NewFlagSet("quick-reply-delete-messages", flag.ContinueOnError)
	shortcutID := fs.Int("shortcut-id", 0, "shortcut ID")
	idsSpec := fs.String("ids", "", "comma-separated message IDs")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	ids, err := parseIntList(*idsSpec)
	if err != nil {
		return err
	}
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	ok, err := c.DeleteQuickReplyMessages(ctx, *shortcutID, ids)
	if err != nil {
		return err
	}
	auditCLI(cfg, "quick-reply-delete-messages", "", "ok", "")
	printJSON(map[string]any{"ok": ok, "deleted": len(ids)})
	return nil
}

// cmdQuickReplyRename renames a shortcut. Usage:
// quick-reply-rename --shortcut-id N --name X
func cmdQuickReplyRename(args []string) error {
	fs := flag.NewFlagSet("quick-reply-rename", flag.ContinueOnError)
	shortcutID := fs.Int("shortcut-id", 0, "shortcut ID")
	name := fs.String("name", "", "new shortcut name")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	ok, err := c.RenameQuickReply(ctx, *shortcutID, *name)
	if err != nil {
		return err
	}
	auditCLI(cfg, "quick-reply-rename", "", "ok", "")
	printJSON(map[string]any{"ok": ok, "renamed": true})
	return nil
}

// cmdQuickReplyReorder reorders shortcuts. Usage:
// quick-reply-reorder --order 1,2,3
func cmdQuickReplyReorder(args []string) error {
	fs := flag.NewFlagSet("quick-reply-reorder", flag.ContinueOnError)
	orderSpec := fs.String("order", "", "comma-separated shortcut IDs in order")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	order, err := parseIntList(*orderSpec)
	if err != nil {
		return err
	}
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	ok, err := c.ReorderQuickReplies(ctx, order)
	if err != nil {
		return err
	}
	auditCLI(cfg, "quick-reply-reorder", "", "ok", "")
	printJSON(map[string]any{"ok": ok, "reordered": true})
	return nil
}

// cmdQuickReplyDelete deletes a shortcut. Usage:
// quick-reply-delete --shortcut-id N
func cmdQuickReplyDelete(args []string) error {
	fs := flag.NewFlagSet("quick-reply-delete", flag.ContinueOnError)
	shortcutID := fs.Int("shortcut-id", 0, "shortcut ID")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	cfg, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	ok, err := c.DeleteQuickReply(ctx, *shortcutID)
	if err != nil {
		return err
	}
	auditCLI(cfg, "quick-reply-delete", "", "ok", "")
	printJSON(map[string]any{"ok": ok, "deleted": true})
	return nil
}

// cmdQuickReplyCheck checks a shortcut name. Usage:
// quick-reply-check --name X
func cmdQuickReplyCheck(args []string) error {
	fs := flag.NewFlagSet("quick-reply-check", flag.ContinueOnError)
	name := fs.String("name", "", "shortcut name")
	fs.SetOutput(os.Stderr)
	_ = fs.Parse(args)
	_, ctx, cancel, c, err := openBusinessClient()
	if err != nil {
		return err
	}
	defer cancel()
	defer c.Close()
	ok, err := c.CheckQuickReply(ctx, *name)
	if err != nil {
		return err
	}
	printJSON(map[string]any{"ok": true, "available": ok})
	return nil
}

// parseIntList parses a comma-separated list of ints.
func parseIntList(s string) ([]int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	var out []int
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil, fmt.Errorf("invalid ID %q", part)
		}
		out = append(out, n)
	}
	return out, nil
}

// cmdCleanOldPhotos deletes old profile photos of a user/bot, keeping newest.
// Usage: clean-old-photos <username>
func cmdCleanOldPhotos(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("clean-old-photos: username required")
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
	kept, deleted, err := c.DeleteOldUserPhotos(ctx, args[0])
	if err != nil {
		auditCLI(cfg, "clean-old-photos", args[0], "error: "+err.Error(), "")
		return err
	}
	auditCLI(cfg, "clean-old-photos", args[0], "ok", "")
	printJSON(map[string]any{"ok": true, "user": args[0], "kept": kept, "deleted": deleted})
	return nil
}

func cmdArchive(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("archive: at least one chat required")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	done := []string{}
	for _, ref := range args {
		if err := c.ArchiveChat(ctx, ref); err != nil {
			auditCLI(cfg, "archive", ref, "error: "+err.Error(), "")
			printJSON(map[string]any{"ok": false, "archived": done, "failed": ref, "error": err.Error()})
			return nil
		}
		auditCLI(cfg, "archive", ref, "ok", "")
		done = append(done, ref)
	}
	printJSON(map[string]any{"ok": true, "archived": done})
	return nil
}

func cmdHideMembers(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("hide-members: chat required")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.HideMembers(ctx, args[0], true); err != nil {
		printJSON(map[string]any{"ok": false, "error": err.Error()})
		return nil
	}
	printJSON(map[string]any{"ok": true, "chat": args[0], "members_hidden": true})
	return nil
}

func cmdChannelAbout(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("channel-about: chat and text required")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	c, err := openClient(ctx, cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	text := ""
	for i, a := range args[1:] {
		if i > 0 {
			text += " "
		}
		text += a
	}
	if err := c.SetChatAbout(ctx, args[0], text); err != nil {
		printJSON(map[string]any{"ok": false, "error": err.Error()})
		return nil
	}
	printJSON(map[string]any{"ok": true, "chat": args[0]})
	return nil
}
