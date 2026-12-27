// Package client wraps the gotd MTProto client with the operations
// GramAgent needs: authorization status, dialogs, history, sending.
//
// All methods require a started client (see Client.Start) and an
// authorized session, except Status, which reports the authorization
// state itself.
package client

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/message"
	"github.com/gotd/td/telegram/message/entity"
	"github.com/gotd/td/telegram/message/styling"
	"github.com/gotd/td/telegram/uploader"
	"github.com/gotd/td/tg"

	"github.com/dalroot/gramagent/internal/config"
	"github.com/dalroot/gramagent/internal/version"
)

// Client is a thin wrapper around telegram.Client.
type Client struct {
	tg  *telegram.Client
	api *tg.Client
	cfg config.Config
}

// New builds a client. The update handler may be nil; in that case the
// client runs in no-updates mode (suitable for one-shot commands).
func New(cfg config.Config, storage telegram.SessionStorage, handler telegram.UpdateHandler) (*Client, error) {
	if !cfg.Configured() {
		return nil, fmt.Errorf("telegram API credentials are not configured (set GRAMAGENT_APP_ID and GRAMAGENT_APP_HASH)")
	}
	// The user proxy setting (none by default). A broken setting fails
	// fast here with a clear message instead of a mysterious dial
	// failure later. A missing proxy file means "none".
	proxyCfg, err := config.LoadProxy(cfg.ProxyPath)
	if err != nil {
		return nil, fmt.Errorf("invalid proxy config: %w", err)
	}
	resolver, err := resolverForProxy(proxyCfg)
	if err != nil {
		return nil, fmt.Errorf("invalid proxy config: %w", err)
	}
	tgClient := telegram.NewClient(cfg.AppID, cfg.AppHash, telegram.Options{
		SessionStorage: storage,
		UpdateHandler:  handler,
		// Anti-spam envelope: spaced writes + FLOOD_WAIT respect.
		Middlewares: []telegram.Middleware{&rateLimitMiddleware{}},
		// Resolver from the user proxy setting (see proxy.go). With
		// type "none" this is exactly the old wiring: Plain dialling
		// through the proxy from the environment. A direct MTProto
		// dial is killed by this environment's egress after the
		// handshake, so the proxy is the only working path here.
		Resolver: resolver,
		Device: telegram.DeviceConfig{
			DeviceModel:    "AgentGram",
			SystemVersion:  "Linux",
			AppVersion:     version.Version,
			SystemLangCode: "en",
			LangCode:       "en",
		},
	})
	return &Client{tg: tgClient, cfg: cfg}, nil
}

// Start connects to Telegram. The context bounds startup only.
func (c *Client) Start(ctx context.Context) error {
	if err := c.tg.Start(ctx); err != nil {
		return err
	}
	c.api = c.tg.API()
	return nil
}

// Run runs the client until ctx is done or fn returns. Use for the daemon.
func (c *Client) Run(ctx context.Context, fn func(ctx context.Context) error) error {
	return c.tg.Run(ctx, func(ctx context.Context) error {
		c.api = c.tg.API()
		return fn(ctx)
	})
}

// Close disconnects. It is safe to call more than once.
func (c *Client) Close() error {
	return c.tg.Close()
}

// API returns the raw MTProto invoker. Valid only while the client runs.
func (c *Client) API() *tg.Client {
	return c.api
}

// AppID returns the Telegram api_id this client uses.
func (c *Client) AppID() int {
	return c.cfg.AppID
}

// AppHash returns the Telegram api_hash this client uses.
func (c *Client) AppHash() string {
	return c.cfg.AppHash
}

// TG returns the underlying gotd client. Needed by the interactive login
// flows, which drive authentication directly.
func (c *Client) TG() *telegram.Client {
	return c.tg
}

// Status reports the authorization state of the current session.
func (c *Client) Status(ctx context.Context) (*auth.Status, error) {
	return c.tg.Auth().Status(ctx)
}

// Self returns the logged-in user.
func (c *Client) Self(ctx context.Context) (*tg.User, error) {
	return c.tg.Self(ctx)
}

// User is the public shape of a Telegram user.
type User struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
	Username  string `json:"username,omitempty"`
	Phone     string `json:"phone,omitempty"`
	Bot       bool   `json:"bot,omitempty"`
}

// FromTGUser converts a tg.User to the public shape.
func FromTGUser(u *tg.User) User {
	if u == nil {
		return User{}
	}
	return User{
		ID:        u.ID,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Username:  u.Username,
		Phone:     u.Phone,
		Bot:       u.Bot,
	}
}

// Dialog is one chat in the dialog list.
type Dialog struct {
	ID              int64  `json:"id"`
	Type            string `json:"type"` // user | bot | chat | channel
	Title           string `json:"title"`
	Username        string `json:"username,omitempty"`
	Unread          int    `json:"unread"`
	LastMessageID   int    `json:"last_message_id,omitempty"`
	LastMessageText string `json:"last_message_text,omitempty"`
	LastMessageDate int64  `json:"last_message_date,omitempty"`
	// LastMessageAction is the service action of the top message
	// (e.g. "joined_telegram") when the top message is a service
	// message; empty for ordinary messages.
	LastMessageAction string `json:"last_message_action,omitempty"`
}

// Button is one inline/reply keyboard button attached to a message.
// Callback data is carried both base64-encoded (exact bytes) and, when
// it is printable text, as a plain string.
type Button struct {
	Text       string `json:"text"`
	Type       string `json:"type"`
	DataBase64 string `json:"data_base64,omitempty"`
	DataText   string `json:"data_text,omitempty"`
	URL        string `json:"url,omitempty"`
	Query      string `json:"query,omitempty"`
	UserID     int64  `json:"user_id,omitempty"`
	CopyText   string `json:"copy_text,omitempty"`
}

// Message is one message from a chat history. Beyond the plain text
// it carries everything an agent needs to actually read the message:
// who sent it (name and username when Telegram reports them), media
// details, rich-message text, entities, forwards, reactions, views
// and service actions — a read must never come back as an empty shell
// for a photo, poll or rich message.
type Message struct {
	ID           int            `json:"id"`
	Type         string         `json:"type,omitempty"` // "message" or "service"
	Date         int64          `json:"date"`
	EditDate     int64          `json:"edit_date,omitempty"`
	Text         string         `json:"text,omitempty"`
	Out          bool           `json:"out"`
	FromID       int64          `json:"from_id,omitempty"`
	FromName     string         `json:"from_name,omitempty"`
	FromUsername string         `json:"from_username,omitempty"`
	ChatID       int64          `json:"chat_id"`
	ReplyTo      int            `json:"reply_to,omitempty"`
	ReplyQuote   string         `json:"reply_quote,omitempty"`
	Buttons      [][]Button     `json:"buttons,omitempty"`
	Media        *MediaInfo     `json:"media,omitempty"`
	Rich         *RichInfo      `json:"rich,omitempty"`
	Entities     []Entity       `json:"entities,omitempty"`
	Forwarded    *ForwardInfo   `json:"forwarded,omitempty"`
	Reactions    []ReactionInfo `json:"reactions,omitempty"`
	Views        int            `json:"views,omitempty"`
	Forwards     int            `json:"forwards,omitempty"`
	GroupedID    int64          `json:"grouped_id,omitempty"`
	ViaBotID     int64          `json:"via_bot_id,omitempty"`
	PostAuthor   string         `json:"post_author,omitempty"`
	Pinned       bool           `json:"pinned,omitempty"`
	Silent       bool           `json:"silent,omitempty"`
	Mentioned    bool           `json:"mentioned,omitempty"`
	TTLPeriod    int            `json:"ttl_period,omitempty"`
	Action       string         `json:"action,omitempty"` // service messages
}

// MediaInfo describes a message's media attachment. Kind is the
// agent-facing category (photo, video, voice, sticker, document,
// contact, geo, poll, webpage, ...); the remaining fields carry
// whatever that kind reports.
type MediaInfo struct {
	Kind          string   `json:"kind"`
	FileName      string   `json:"file_name,omitempty"`
	MimeType      string   `json:"mime_type,omitempty"`
	SizeBytes     int64    `json:"size_bytes,omitempty"`
	Width         int      `json:"width,omitempty"`
	Height        int      `json:"height,omitempty"`
	DurationSec   int      `json:"duration_seconds,omitempty"`
	Title         string   `json:"title,omitempty"`
	Performer     string   `json:"performer,omitempty"`
	Voice         bool     `json:"voice,omitempty"`
	Round         bool     `json:"round,omitempty"`
	StickerAlt    string   `json:"sticker_alt,omitempty"`
	PhotoSizes    []string `json:"photo_sizes,omitempty"`
	Spoiler       bool     `json:"spoiler,omitempty"`
	TTLSeconds    int      `json:"ttl_seconds,omitempty"`
	URL           string   `json:"url,omitempty"`
	SiteName      string   `json:"site_name,omitempty"`
	Description   string   `json:"description,omitempty"`
	Author        string   `json:"author,omitempty"`
	Question      string   `json:"question,omitempty"`
	Options       []string `json:"options,omitempty"`
	TotalVoters   int      `json:"total_voters,omitempty"`
	Latitude      float64  `json:"latitude,omitempty"`
	Longitude     float64  `json:"longitude,omitempty"`
	PlaceTitle    string   `json:"place_title,omitempty"`
	Address       string   `json:"address,omitempty"`
	ContactName   string   `json:"contact_name,omitempty"`
	ContactPhone  string   `json:"contact_phone,omitempty"`
	ContactUserID int64    `json:"contact_user_id,omitempty"`
	DiceEmoticon  string   `json:"dice_emoticon,omitempty"`
	DiceValue     int      `json:"dice_value,omitempty"`
	StoryID       int      `json:"story_id,omitempty"`
	StoryPeerID   int64    `json:"story_peer_id,omitempty"`
	StarsAmount   int64    `json:"stars_amount,omitempty"`
	MediaCount    int      `json:"media_count,omitempty"`
}

// RichInfo carries a rich (Instant-View style) message flattened to
// text, plus how many photos/documents its blocks reference.
type RichInfo struct {
	Text      string `json:"text,omitempty"`
	Blocks    int    `json:"blocks,omitempty"`
	Photos    int    `json:"photos,omitempty"`
	Documents int    `json:"documents,omitempty"`
}

// Entity is one formatted span of a message text.
type Entity struct {
	Type     string `json:"type"`
	Offset   int    `json:"offset"`
	Length   int    `json:"length"`
	URL      string `json:"url,omitempty"`
	UserID   int64  `json:"user_id,omitempty"`
	Language string `json:"language,omitempty"`
}

// ForwardInfo describes where a forwarded message came from.
type ForwardInfo struct {
	FromID       int64  `json:"from_id,omitempty"`
	FromName     string `json:"from_name,omitempty"`
	Date         int64  `json:"date,omitempty"`
	ChannelPost  int    `json:"channel_post,omitempty"`
	PostAuthor   string `json:"post_author,omitempty"`
	SavedFromID  int64  `json:"saved_from_id,omitempty"`
	SavedFromMsg int    `json:"saved_from_msg_id,omitempty"`
}

// ReactionInfo is one reaction kind on a message with its count.
type ReactionInfo struct {
	Emoticon      string `json:"emoticon,omitempty"`
	CustomEmojiID int64  `json:"custom_emoji_id,omitempty"`
	Paid          bool   `json:"paid,omitempty"`
	Count         int    `json:"count"`
	Chosen        bool   `json:"chosen,omitempty"`
}

// parseButtons extracts keyboard buttons (with callback data) from a
// message's reply markup. Returns nil when there is no keyboard.
func parseButtons(markup tg.ReplyMarkupClass) [][]Button {
	switch m := markup.(type) {
	case *tg.ReplyInlineMarkup:
		rows := make([][]Button, 0, len(m.Rows))
		for _, row := range m.Rows {
			buttons := make([]Button, 0, len(row.Buttons))
			for _, b := range row.Buttons {
				btn := Button{Text: b.Text, Type: "inline"}
				switch t := b.Type.(type) {
				case *tg.InlineButtonTypeCallback:
					btn.Type = "callback"
					btn.DataBase64 = base64.StdEncoding.EncodeToString(t.Data)
					if isPrintableText(t.Data) {
						btn.DataText = string(t.Data)
					}
				case *tg.InlineButtonTypeURL:
					btn.Type, btn.URL = "url", t.URL
				case *tg.InlineButtonTypeURLAuth:
					btn.Type, btn.URL = "url_auth", t.URL
				case *tg.InlineButtonTypeWebView:
					btn.Type, btn.URL = "web_view", t.URL
				case *tg.InlineButtonTypeSwitchInline:
					btn.Type, btn.Query = "switch_inline", t.Query
				case *tg.InlineButtonTypeUserProfile:
					btn.Type, btn.UserID = "user_profile", t.UserID
				case *tg.InlineButtonTypeCopy:
					btn.Type, btn.CopyText = "copy", t.CopyText
				case *tg.InlineButtonTypeGame:
					btn.Type = "game"
				case *tg.InlineButtonTypeBuy:
					btn.Type = "buy"
				case *tg.InlineButtonTypeDisabled:
					btn.Type = "disabled"
				}
				buttons = append(buttons, btn)
			}
			rows = append(rows, buttons)
		}
		return rows
	case *tg.ReplyKeyboardMarkup:
		rows := make([][]Button, 0, len(m.Rows))
		for _, row := range m.Rows {
			buttons := make([]Button, 0, len(row.Buttons))
			for _, b := range row.Buttons {
				buttons = append(buttons, Button{Text: b.Text, Type: "reply_keyboard"})
			}
			rows = append(rows, buttons)
		}
		return rows
	default:
		return nil
	}
}

func isPrintableText(data []byte) bool {
	for _, c := range data {
		if c < 0x20 && c != '\n' && c != '\t' {
			return false
		}
	}
	return len(data) > 0
}

// Dialogs lists the most recent dialogs, newest first.
// dialogWithPeer is a Dialog plus the input peer that addresses it,
// built from the entities of the same GetDialogs page (which carry
// the access hashes). peer is nil when the page did not carry the
// entity for the dialog.
type dialogWithPeer struct {
	Dialog
	peer    tg.InputPeerClass
	channel *tg.Channel
	chat    *tg.Chat
	user    *tg.User
}

// dialogPage is one parsed GetDialogs page plus the offset that
// fetches the next page.
type dialogPage struct {
	dialogs  []dialogWithPeer
	count    int // total dialogs on the account, when Telegram reports it
	nextDate int
	nextID   int
	nextPeer tg.InputPeerClass
	hasNext  bool
	rawCount int // dialogs in the raw page, before parsing skips
}

// Dialogs returns up to limit dialogs, paging through GetDialogs
// (Telegram caps one request at 100) until the limit is reached or
// the dialog list is exhausted.
func (c *Client) Dialogs(ctx context.Context, limit int) ([]Dialog, error) {
	if limit <= 0 {
		limit = 20
	}
	all, _, err := c.allDialogs(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]Dialog, 0, len(all))
	for _, d := range all {
		out = append(out, d.Dialog)
	}
	return out, nil
}

// allDialogs pages through the whole dialog list. max > 0 stops
// once max dialogs are collected. It returns the dialogs and the
// total dialog count Telegram reported (0 when unreported).
func (c *Client) allDialogs(ctx context.Context, max int) ([]dialogWithPeer, int, error) {
	var out []dialogWithPeer
	seen := make(map[string]bool)
	total := 0
	offsetDate, offsetID := 0, 0
	var offsetPeer tg.InputPeerClass = &tg.InputPeerEmpty{}
	for page := 0; page < 500; page++ {
		p, err := c.dialogsPage(ctx, offsetDate, offsetID, offsetPeer)
		if err != nil {
			return out, total, err
		}
		if p.count > 0 {
			total = p.count
		}
		for _, d := range p.dialogs {
			key := d.Type + ":" + strconv.FormatInt(d.ID, 10)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, d)
		}
		if max > 0 && len(out) >= max {
			return out[:max], total, nil
		}
		if total > 0 && len(out) >= total {
			break
		}
		if !p.hasNext || p.rawCount == 0 {
			break
		}
		offsetDate, offsetID, offsetPeer = p.nextDate, p.nextID, p.nextPeer
	}
	return out, total, nil
}

func (c *Client) dialogsPage(ctx context.Context, offsetDate, offsetID int, offsetPeer tg.InputPeerClass) (dialogPage, error) {
	res, err := c.api.MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{
		Limit:      100,
		OffsetDate: offsetDate,
		OffsetID:   offsetID,
		OffsetPeer: offsetPeer,
	})
	if err != nil {
		return dialogPage{}, err
	}
	return parseDialogsPage(res), nil
}

func parseDialogsPage(res tg.MessagesDialogsClass) dialogPage {
	var dialogs []tg.DialogClass
	var msgs []tg.MessageClass
	var chats []tg.ChatClass
	var users []tg.UserClass
	count := 0

	switch v := res.(type) {
	case *tg.MessagesDialogs:
		dialogs, msgs, chats, users = v.Dialogs, v.Messages, v.Chats, v.Users
		count = len(v.Dialogs)
	case *tg.MessagesDialogsSlice:
		dialogs, msgs, chats, users = v.Dialogs, v.Messages, v.Chats, v.Users
		count = v.Count
	default:
		return dialogPage{}
	}

	usersByID := make(map[int64]*tg.User, len(users))
	for _, u := range users {
		if user, ok := u.(*tg.User); ok {
			usersByID[user.ID] = user
		}
	}
	chatsByID := make(map[int64]tg.ChatClass, len(chats))
	for _, ch := range chats {
		switch v := ch.(type) {
		case *tg.Chat:
			chatsByID[v.ID] = v
		case *tg.Channel:
			chatsByID[v.ID] = v
		}
	}
	lastByID := make(map[int]*tg.Message, len(msgs))
	lastServiceByID := make(map[int]*tg.MessageService, len(msgs))
	for _, m := range msgs {
		switch msg := m.(type) {
		case *tg.Message:
			lastByID[msg.ID] = msg
		case *tg.MessageService:
			lastServiceByID[msg.ID] = msg
		}
	}

	page := dialogPage{count: count, rawCount: len(dialogs)}
	for _, d := range dialogs {
		dlg, ok := d.(*tg.Dialog)
		if !ok {
			continue
		}
		item := dialogWithPeer{Dialog: Dialog{
			Unread:        dlg.UnreadCount,
			LastMessageID: dlg.TopMessage,
		}}
		switch peer := dlg.Peer.(type) {
		case *tg.PeerUser:
			item.Type = "user"
			item.ID = peer.UserID
			if u := usersByID[peer.UserID]; u != nil {
				item.Title = userDisplayName(u)
				item.Username = u.Username
				item.user = u
				if u.Bot {
					item.Type = "bot"
				}
				item.peer = &tg.InputPeerUser{UserID: u.ID, AccessHash: u.AccessHash}
			}
		case *tg.PeerChat:
			item.Type = "chat"
			item.ID = peer.ChatID
			if ch, ok := chatsByID[peer.ChatID].(*tg.Chat); ok {
				item.Title = ch.Title
				item.chat = ch
			}
			item.peer = &tg.InputPeerChat{ChatID: peer.ChatID}
		case *tg.PeerChannel:
			item.Type = "channel"
			item.ID = peer.ChannelID
			if ch, ok := chatsByID[peer.ChannelID].(*tg.Channel); ok {
				item.Title = ch.Title
				item.Username = ch.Username
				item.channel = ch
				item.peer = &tg.InputPeerChannel{ChannelID: ch.ID, AccessHash: ch.AccessHash}
			}
		default:
			continue
		}
		if last := lastByID[dlg.TopMessage]; last != nil {
			item.LastMessageText = last.Message
			item.LastMessageDate = int64(last.Date)
		} else if svc := lastServiceByID[dlg.TopMessage]; svc != nil {
			item.LastMessageDate = int64(svc.Date)
			item.LastMessageAction = serviceActionName(svc.Action)
		}
		page.dialogs = append(page.dialogs, item)
	}
	if n := len(page.dialogs); n > 0 {
		last := page.dialogs[n-1]
		if last.peer != nil && last.LastMessageDate > 0 {
			page.hasNext = true
			page.nextDate = int(last.LastMessageDate)
			page.nextID = last.LastMessageID
			page.nextPeer = last.peer
		}
	}
	return page
}

func parseDialogs(res tg.MessagesDialogsClass) []Dialog {
	page := parseDialogsPage(res)
	out := make([]Dialog, 0, len(page.dialogs))
	for _, d := range page.dialogs {
		out = append(out, d.Dialog)
	}
	return out
}

// History returns the most recent messages of a chat. peer may be a
// username (with or without @), a phone number, a deep link, or a
// numeric chat ID from the dialog list.
//
// Reading a chat marks it as read, exactly like opening it in a
// Telegram client: the sender sees the messages as seen. A failed
// mark must not fail the read itself, so it is best effort.
// History returns the latest messages of a chat. offsetID pages
// backwards: 0 means the newest messages; pass the oldest message ID
// seen so far to fetch the next older page.
func (c *Client) History(ctx context.Context, peer string, limit int, offsetID int) ([]Message, error) {
	if limit <= 0 {
		limit = 20
	}
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return nil, err
	}
	msgs, _, _, err := c.historyPage(ctx, inputPeer, limit, offsetID)
	if err != nil {
		return nil, err
	}
	if len(msgs) > 0 {
		maxID := 0
		for _, m := range msgs {
			if m.ID > maxID {
				maxID = m.ID
			}
		}
		// MarkRead routes channels to channels.readHistory; a plain
		// messages.readHistory is wrong for channel peers.
		_ = c.MarkRead(ctx, inputPeer, maxID)
	}
	return msgs, nil
}

// HistoryNoMark reads a history page like History but never marks
// the chat read. Cleanup scans use it so inspecting a dialog does
// not change its read state. It also returns the total message
// count Telegram reports for the chat.
func (c *Client) HistoryNoMark(ctx context.Context, peer string, limit int, offsetID int) ([]Message, int, error) {
	if limit <= 0 {
		limit = 20
	}
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return nil, 0, err
	}
	msgs, total, _, err := c.historyPage(ctx, inputPeer, limit, offsetID)
	return msgs, total, err
}

// historyPage fetches one GetHistory page for an already-resolved
// peer. It returns the parsed messages, the total history count
// Telegram reports, and the raw message count in the page (before
// parsing skips empty messages).
func (c *Client) historyPage(ctx context.Context, peer tg.InputPeerClass, limit int, offsetID int) ([]Message, int, int, error) {
	res, err := c.api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
		Peer:     peer,
		Limit:    limit,
		OffsetID: offsetID,
	})
	if err != nil {
		return nil, 0, 0, err
	}
	return parseMessages(res), historyTotal(res), rawMessageCount(res), nil
}

func historyTotal(res tg.MessagesMessagesClass) int {
	switch v := res.(type) {
	case *tg.MessagesMessages:
		return len(v.Messages)
	case *tg.MessagesMessagesSlice:
		return v.Count
	case *tg.MessagesChannelMessages:
		return v.Count
	default:
		return 0
	}
}

func rawMessageCount(res tg.MessagesMessagesClass) int {
	switch v := res.(type) {
	case *tg.MessagesMessages:
		return len(v.Messages)
	case *tg.MessagesMessagesSlice:
		return len(v.Messages)
	case *tg.MessagesChannelMessages:
		return len(v.Messages)
	default:
		return 0
	}
}

// ExportHistory returns a chat's full message history, oldest first,
// paging backwards with offsetID until no messages remain or max
// messages have been collected. max <= 0 means no limit. Each page
// fetches up to 100 messages (Telegram's per-call cap).
func (c *Client) ExportHistory(ctx context.Context, peer string, max int) ([]Message, error) {
	var all []Message
	offsetID := 0
	for {
		if max > 0 && len(all) >= max {
			break
		}
		limit := 100
		if max > 0 && max-len(all) < limit {
			limit = max - len(all)
		}
		msgs, err := c.History(ctx, peer, limit, offsetID)
		if err != nil {
			return all, err
		}
		if len(msgs) == 0 {
			break
		}
		all = append(all, msgs...)
		offsetID = msgs[len(msgs)-1].ID
		if len(msgs) < limit {
			break
		}
	}
	// Reverse to chronological order (oldest first).
	for i, j := 0, len(all)-1; i < j; i, j = i+1, j-1 {
		all[i], all[j] = all[j], all[i]
	}
	return all, nil
}

// MarkRead marks the messages of a peer as read up to maxID, like
// opening the chat in a Telegram client. It is best effort: callers
// should log and ignore errors, never fail the surrounding work.
// Channel peers use channels.readHistory; everyone else uses
// messages.readHistory.
func (c *Client) MarkRead(ctx context.Context, peer tg.InputPeerClass, maxID int) error {
	if ch, ok := peer.(*tg.InputPeerChannel); ok {
		_, err := c.api.ChannelsReadHistory(ctx, &tg.ChannelsReadHistoryRequest{
			Channel: &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash},
			MaxID:   maxID,
		})
		return err
	}
	_, err := c.api.MessagesReadHistory(ctx, &tg.MessagesReadHistoryRequest{
		Peer:  peer,
		MaxID: maxID,
	})
	return err
}

// ReadTarget extracts the peer, message ID and outgoing flag from a
// new-message update's message. It returns false for message types
// that carry no readable message.
func ReadTarget(m tg.MessageClass) (tg.PeerClass, int, bool, bool) {
	switch v := m.(type) {
	case *tg.Message:
		return v.PeerID, v.ID, v.Out, true
	case *tg.MessageService:
		return v.PeerID, v.ID, v.Out, true
	default:
		return nil, 0, false, false
	}
}

// InputPeerForMessage builds the input peer for a message's peer using
// the entities from the same update, which carry the access hashes.
// It returns false when the peer cannot be resolved (unknown user or
// channel not in the update's entities).
func InputPeerForMessage(peer tg.PeerClass, e tg.Entities) (tg.InputPeerClass, bool) {
	switch p := peer.(type) {
	case *tg.PeerUser:
		u := e.Users[p.UserID]
		if u == nil {
			return nil, false
		}
		return &tg.InputPeerUser{UserID: u.ID, AccessHash: u.AccessHash}, true
	case *tg.PeerChat:
		return &tg.InputPeerChat{ChatID: p.ChatID}, true
	case *tg.PeerChannel:
		ch := e.Channels[p.ChannelID]
		if ch == nil {
			return nil, false
		}
		return &tg.InputPeerChannel{ChannelID: ch.ID, AccessHash: ch.AccessHash}, true
	default:
		return nil, false
	}
}

func parseMessages(res tg.MessagesMessagesClass) []Message {
	var msgs []tg.MessageClass
	switch v := res.(type) {
	case *tg.MessagesMessages:
		msgs = v.Messages
	case *tg.MessagesMessagesSlice:
		msgs = v.Messages
	case *tg.MessagesChannelMessages:
		// messages.getHistory on a channel returns
		// messages.channelMessages, not messages.messages — without
		// this case every channel read came back empty.
		msgs = v.Messages
	default:
		return nil
	}
	users, chats := resultPeers(res)
	out := make([]Message, 0, len(msgs))
	for _, m := range msgs {
		switch msg := m.(type) {
		case *tg.Message:
			out = append(out, convertMessage(msg, users, chats))
		case *tg.MessageService:
			out = append(out, convertServiceMessage(msg, users, chats))
		default:
			// MessageEmpty and friends carry nothing to read.
			continue
		}
	}
	return out
}

// resultPeers extracts the user/chat maps a history result carries,
// so senders can be named instead of reported as bare IDs.
func resultPeers(res tg.MessagesMessagesClass) (map[int64]*tg.User, map[int64]tg.ChatClass) {
	var rawUsers []tg.UserClass
	var rawChats []tg.ChatClass
	switch v := res.(type) {
	case *tg.MessagesMessages:
		rawUsers, rawChats = v.Users, v.Chats
	case *tg.MessagesMessagesSlice:
		rawUsers, rawChats = v.Users, v.Chats
	case *tg.MessagesChannelMessages:
		rawUsers, rawChats = v.Users, v.Chats
	}
	users := map[int64]*tg.User{}
	for _, u := range rawUsers {
		if user, ok := u.(*tg.User); ok {
			users[user.ID] = user
		}
	}
	chats := map[int64]tg.ChatClass{}
	for _, ch := range rawChats {
		switch c := ch.(type) {
		case *tg.Channel:
			chats[c.ID] = c
		case *tg.Chat:
			chats[c.ID] = c
		case *tg.ChannelForbidden:
			chats[c.ID] = c
		case *tg.ChatForbidden:
			chats[c.ID] = c
		}
	}
	return users, chats
}

// senderOf resolves a FromID peer to a display name and username.
func senderOf(from tg.PeerClass, users map[int64]*tg.User, chats map[int64]tg.ChatClass) (string, string) {
	if from == nil {
		return "", ""
	}
	id := peerIDNum(from)
	switch from.(type) {
	case *tg.PeerUser:
		if u, ok := users[id]; ok {
			return displayName(u), u.Username
		}
	case *tg.PeerChannel:
		if c, ok := chats[id].(*tg.Channel); ok {
			return c.Title, c.Username
		}
		if c, ok := chats[id].(*tg.ChannelForbidden); ok {
			return c.Title, ""
		}
	case *tg.PeerChat:
		if c, ok := chats[id].(*tg.Chat); ok {
			return c.Title, ""
		}
		if c, ok := chats[id].(*tg.ChatForbidden); ok {
			return c.Title, ""
		}
	}
	return "", ""
}

// convertMessage turns one MTProto message into a complete Message.
func convertMessage(msg *tg.Message, users map[int64]*tg.User, chats map[int64]tg.ChatClass) Message {
	fromName, fromUsername := senderOf(msg.FromID, users, chats)
	item := Message{
		ID:           msg.ID,
		Type:         "message",
		Date:         int64(msg.Date),
		EditDate:     int64(msg.EditDate),
		Text:         msg.Message,
		Out:          msg.Out,
		FromID:       peerID(msg.FromID),
		FromName:     fromName,
		FromUsername: fromUsername,
		ChatID:       peerID(msg.PeerID),
		Views:        msg.Views,
		Forwards:     msg.Forwards,
		GroupedID:    msg.GroupedID,
		ViaBotID:     msg.ViaBotID,
		PostAuthor:   msg.PostAuthor,
		Pinned:       msg.Pinned,
		Silent:       msg.Silent,
		Mentioned:    msg.Mentioned,
		TTLPeriod:    msg.TTLPeriod,
	}
	if h, ok := msg.ReplyTo.(*tg.MessageReplyHeader); ok {
		item.ReplyTo = h.ReplyToMsgID
		item.ReplyQuote = h.QuoteText
	}
	item.Buttons = parseButtons(msg.ReplyMarkup)
	item.Entities = parseEntities(msg.Entities)
	item.Forwarded = parseForward(msg)
	item.Reactions = parseReactions(msg.Reactions)
	if msg.Media != nil {
		item.Media = parseMedia(msg.Media)
	}
	if rich := parseRichMessage(msg); rich != nil {
		item.Rich = rich
		if item.Text == "" {
			item.Text = rich.Text
		}
	}
	return item
}

// convertServiceMessage turns a service message (join, pin, title
// change, ...) into a Message carrying its action instead of dropping
// it from the read.
func convertServiceMessage(msg *tg.MessageService, users map[int64]*tg.User, chats map[int64]tg.ChatClass) Message {
	fromName, fromUsername := senderOf(msg.FromID, users, chats)
	item := Message{
		ID:           msg.ID,
		Type:         "service",
		Date:         int64(msg.Date),
		Out:          msg.Out,
		FromID:       peerID(msg.FromID),
		FromName:     fromName,
		FromUsername: fromUsername,
		ChatID:       peerID(msg.PeerID),
		Silent:       msg.Silent,
		Mentioned:    msg.Mentioned,
		TTLPeriod:    msg.TTLPeriod,
		Action:       serviceActionName(msg.Action),
		Reactions:    parseReactions(msg.Reactions),
	}
	if h, ok := msg.ReplyTo.(*tg.MessageReplyHeader); ok {
		item.ReplyTo = h.ReplyToMsgID
	}
	return item
}

// Send sends a text message to a chat and returns the sent message ID
// (0 if Telegram did not report one).
func (c *Client) Send(ctx context.Context, peer, text string) (int, error) {
	return c.SendReply(ctx, peer, text, 0)
}

// SendReply sends a text message to a chat, optionally as a threaded
// reply to replyTo (> 0). Returns the sent message ID (0 if Telegram
// did not report one).
func (c *Client) SendReply(ctx context.Context, peer, text string, replyTo int) (int, error) {
	if strings.TrimSpace(text) == "" {
		return 0, fmt.Errorf("message text is empty")
	}
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return 0, err
	}
	sender := message.NewSender(c.api)
	b := sender.To(inputPeer).CloneBuilder()
	if replyTo > 0 {
		b = b.Reply(replyTo)
	}
	upd, err := b.Text(ctx, text)
	if err != nil {
		return 0, err
	}
	return extractSentMessageID(upd), nil
}

// SendRich sends a message with Telegram formatting parsed from a
// small markdown subset: ```lang fenced blocks``` become code blocks
// (Pre), `inline` becomes Code, and **text** becomes Bold. Everything
// else is plain text. Code spans render copyable in Telegram clients.
func (c *Client) SendRich(ctx context.Context, peer, markdown string, replyTo int) (int, error) {
	if strings.TrimSpace(markdown) == "" {
		return 0, fmt.Errorf("message text is empty")
	}
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return 0, err
	}
	sender := message.NewSender(c.api)
	b := sender.To(inputPeer).CloneBuilder()
	if replyTo > 0 {
		b = b.Reply(replyTo)
	}
	upd, err := b.StyledText(ctx, parseMarkdown(markdown)...)
	if err != nil {
		return 0, err
	}
	return extractSentMessageID(upd), nil
}

// EditRich replaces the text of an existing own message with rich
// markdown (same subset as SendRich).
func (c *Client) EditRich(ctx context.Context, peer string, msgID int, markdown string) error {
	if strings.TrimSpace(markdown) == "" {
		return fmt.Errorf("message text is empty")
	}
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return err
	}
	eb := &entity.Builder{}
	if err := styling.Perform(eb, parseMarkdown(markdown)...); err != nil {
		return err
	}
	text, entities := eb.Complete()
	req := &tg.MessagesEditMessageRequest{
		Peer:    inputPeer,
		ID:      msgID,
		Message: text,
	}
	if len(entities) > 0 {
		req.Entities = entities
	}
	_, err = c.api.MessagesEditMessage(ctx, req)
	return err
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func shiftEntity(e tg.MessageEntityClass, base int) {
	switch v := e.(type) {
	case *tg.MessageEntityBold:
		v.Offset += base
	case *tg.MessageEntityItalic:
		v.Offset += base
	case *tg.MessageEntityCode:
		v.Offset += base
	case *tg.MessageEntityPre:
		v.Offset += base
	case *tg.MessageEntityBlockquote:
		v.Offset += base
	case *tg.MessageEntityTextURL:
		v.Offset += base
	case *tg.MessageEntityStrike:
		v.Offset += base
	case *tg.MessageEntityUnderline:
		v.Offset += base
	case *tg.MessageEntitySpoiler:
		v.Offset += base
	}
}

// parseMarkdown converts the supported markdown subset into styled
// text options. Fenced blocks are handled first; blockquote groups
// next ("> " normal, ">> " collapsed/expandable); inline code and
// bold are parsed in the remaining segments.
func parseMarkdown(md string) []styling.StyledTextOption {
	var out []styling.StyledTextOption
	rest := md
	for {
		start := strings.Index(rest, "```")
		if start == -1 {
			out = append(out, parseQuotes(rest)...)
			break
		}
		out = append(out, parseQuotes(rest[:start])...)
		rest = rest[start+3:]
		lang := ""
		if nl := strings.Index(rest, "\n"); nl != -1 && nl <= 20 {
			lang = strings.TrimSpace(rest[:nl])
			rest = rest[nl+1:]
		}
		end := strings.Index(rest, "```")
		if end == -1 {
			out = append(out, styling.Pre(rest, lang))
			break
		}
		out = append(out, styling.Pre(strings.TrimSuffix(rest[:end], "\n"), lang))
		rest = rest[end+3:]
	}
	return out
}

// parseQuotes splits a segment into blockquote groups and plain runs.
// Consecutive lines starting with ">> " (or a bare ">>") form one
// collapsed (expandable) blockquote; lines starting with "> " form a
// normal blockquote. Everything else goes through parseInline.
func parseQuotes(s string) []styling.StyledTextOption {
	var out []styling.StyledTextOption
	lines := strings.SplitAfter(s, "\n")
	var plain strings.Builder
	flushPlain := func() {
		if plain.Len() > 0 {
			out = append(out, parseInline(plain.String())...)
			plain.Reset()
		}
	}
	i := 0
	for i < len(lines) {
		line := strings.TrimSuffix(lines[i], "\n")
		collapsed := strings.HasPrefix(line, ">> ") || line == ">>"
		normal := !collapsed && (strings.HasPrefix(line, "> ") || line == ">")
		if !collapsed && !normal {
			plain.WriteString(lines[i])
			i++
			continue
		}
		flushPlain()
		var quote []string
		for i < len(lines) {
			l := strings.TrimSuffix(lines[i], "\n")
			if collapsed && (strings.HasPrefix(l, ">> ") || l == ">>") {
				quote = append(quote, strings.TrimPrefix(strings.TrimPrefix(l, ">> "), ">>"))
				i++
				continue
			}
			if normal && (strings.HasPrefix(l, "> ") || l == ">") {
				quote = append(quote, strings.TrimPrefix(strings.TrimPrefix(l, "> "), ">"))
				i++
				continue
			}
			break
		}
		text := strings.Join(quote, "\n")
		if i < len(lines) {
			text += "\n"
		}
		out = append(out, styling.Blockquote(text, collapsed))
	}
	flushPlain()
	return out
}

// parseInline handles `code`, **bold** and [text](url) spans in a
// plain segment.
func parseInline(s string) []styling.StyledTextOption {
	var out []styling.StyledTextOption
	for len(s) > 0 {
		codeAt := strings.Index(s, "`")
		boldAt := strings.Index(s, "**")
		linkAt := -1
		if i := strings.Index(s, "]("); i > 0 {
			if j := strings.LastIndex(s[:i], "["); j != -1 {
				if k := strings.Index(s[i+2:], ")"); k > 0 && !strings.ContainsAny(s[i+2:i+2+k], " \t\n") {
					linkAt = j
				}
			}
		}
		next, kind := -1, ""
		for _, cand := range []struct {
			at   int
			kind string
		}{{codeAt, "code"}, {boldAt, "bold"}, {linkAt, "link"}} {
			if cand.at != -1 && (next == -1 || cand.at < next) {
				next, kind = cand.at, cand.kind
			}
		}
		if next == -1 {
			out = append(out, styling.Plain(s))
			break
		}
		if next > 0 {
			out = append(out, styling.Plain(s[:next]))
		}
		s = s[next:]
		if kind == "code" {
			end := strings.Index(s[1:], "`")
			if end == -1 {
				out = append(out, styling.Plain(s))
				break
			}
			out = append(out, styling.Code(s[1:1+end]))
			s = s[1+end+1:]
		} else if kind == "link" {
			mid := strings.Index(s, "](")
			end := strings.Index(s[mid+2:], ")")
			out = append(out, styling.TextURL(s[1:mid], s[mid+2:mid+2+end]))
			s = s[mid+2+end+1:]
		} else {
			end := strings.Index(s[2:], "**")
			if end == -1 {
				out = append(out, styling.Plain(s))
				break
			}
			out = append(out, styling.Bold(s[2:2+end]))
			s = s[2+end+2:]
		}
	}
	return out
}

// AllowChat reports whether target may be read from or sent to, per
// the chat allowlist. An empty allowlist allows everything. The
// target is resolved to a numeric ID so numeric allowlist entries
// match even when the caller passed a username.
func (c *Client) AllowChat(ctx context.Context, allowlistPath, target string) (bool, error) {
	l, err := config.LoadAllowlist(allowlistPath)
	if err != nil {
		return false, err
	}
	if l.Empty() {
		return true, nil
	}
	inputPeer, err := c.ResolvePeer(ctx, target)
	if err != nil {
		return false, err
	}
	var id int64
	switch p := inputPeer.(type) {
	case *tg.InputPeerUser:
		id = p.UserID
	case *tg.InputPeerChat:
		id = p.ChatID
	case *tg.InputPeerChannel:
		id = p.ChannelID
	}
	return l.Allows(id, target), nil
}

// checkMediaPath verifies a local file may be sent as media: it must
// exist, be absolute, and live under one of the configured photo
// directories (symlinks resolved, so no traversal out). The same
// directories gate /send-photo and /send-video.
func (c *Client) checkMediaPath(path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("file path must be absolute: %s", path)
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("file not accessible: %w", err)
	}
	for _, dir := range c.cfg.PhotoDirs {
		abs, err := filepath.Abs(dir)
		if err != nil {
			continue
		}
		if r, err := filepath.EvalSymlinks(abs); err == nil {
			abs = r
		}
		if resolved == abs || strings.HasPrefix(resolved, abs+string(os.PathSeparator)) {
			return nil
		}
	}
	return fmt.Errorf("file path %s is outside the allowed directories (%s)", path, strings.Join(c.cfg.PhotoDirs, ", "))
}

// SendPhoto uploads a local image file and sends it as a photo,
// optionally with a caption. Returns the sent message ID (0 if
// Telegram did not report one).
func (c *Client) SendPhoto(ctx context.Context, peer, filePath, caption string) (int, error) {
	if err := c.checkMediaPath(filePath); err != nil {
		return 0, err
	}
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return 0, err
	}
	f, err := os.Open(filePath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if info.Size() == 0 {
		return 0, fmt.Errorf("file is empty: %s", filePath)
	}
	up := uploader.NewUploader(c.api)
	inputFile, err := up.Upload(ctx, uploader.NewUpload(filepath.Base(filePath), f, info.Size()))
	if err != nil {
		return 0, err
	}
	sender := message.NewSender(c.api)
	var opts []styling.StyledTextOption
	if strings.TrimSpace(caption) != "" {
		opts = parseMarkdown(caption)
	}
	upd, err := sender.To(inputPeer).CloneBuilder().UploadedPhoto(ctx, inputFile, opts...)
	if err != nil {
		return 0, err
	}
	return extractSentMessageID(upd), nil
}

// JoinInvite joins a private channel or group via its invite hash — the
// part after "t.me/+" in an invite link (a full link is accepted too).
// It returns the joined chat's dialog ID and title. If the account is
// already a member, it returns the chat without joining again.
func (c *Client) JoinInvite(ctx context.Context, linkOrHash string) (int64, string, error) {
	hash := strings.TrimSpace(linkOrHash)
	if i := strings.LastIndex(hash, "/+"); i >= 0 {
		hash = hash[i+2:]
	}
	hash = strings.Trim(hash, "/")
	if hash == "" {
		return 0, "", fmt.Errorf("invite hash is empty")
	}
	invite, err := c.api.MessagesCheckChatInvite(ctx, hash)
	if err != nil {
		return 0, "", err
	}
	if already, ok := invite.(*tg.ChatInviteAlready); ok {
		return chatInfo(already.Chat)
	}
	res, err := c.api.MessagesImportChatInvite(ctx, hash)
	if err != nil {
		return 0, "", err
	}
	okRes, ok := res.(*tg.MessagesChatInviteJoinResultOk)
	if !ok {
		return 0, "", fmt.Errorf("unexpected join result: %T", res)
	}
	chats := updatesChats(okRes.Updates)
	if len(chats) == 0 {
		return 0, "", fmt.Errorf("joined, but Telegram did not report the chat")
	}
	return chatInfo(chats[0])
}

// JoinPublic joins a public channel or group by its username
// ("Novex_Guard", "@Novex_Guard" or "t.me/Novex_Guard"). It returns
// the joined chat's dialog ID and title. If the account is already a
// member, Telegram returns the chat without joining again.
func (c *Client) JoinPublic(ctx context.Context, username string) (int64, string, error) {
	name := strings.TrimSpace(username)
	name = strings.TrimPrefix(name, "https://")
	name = strings.TrimPrefix(name, "http://")
	name = strings.TrimPrefix(name, "t.me/")
	name = strings.TrimPrefix(name, "@")
	name = strings.Trim(name, "/")
	if name == "" {
		return 0, "", fmt.Errorf("username is empty")
	}
	res, err := c.api.ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{Username: name})
	if err != nil {
		return 0, "", err
	}
	var input *tg.InputChannel
	for _, ch := range res.Chats {
		if channel, ok := ch.(*tg.Channel); ok {
			input = &tg.InputChannel{ChannelID: channel.ID, AccessHash: channel.AccessHash}
			break
		}
	}
	if input == nil {
		return 0, "", fmt.Errorf("@%s is not a public channel or group", name)
	}
	res2, err := c.api.ChannelsJoinChannel(ctx, &tg.ChannelsJoinChannelRequest{Channel: input})
	if err != nil {
		return 0, "", err
	}
	okRes, ok := res2.(*tg.MessagesChatInviteJoinResultOk)
	if !ok {
		return 0, "", fmt.Errorf("unexpected join result: %T", res2)
	}
	chats := updatesChats(okRes.Updates)
	if len(chats) == 0 {
		return 0, "", fmt.Errorf("joined, but Telegram did not report the chat")
	}
	return chatInfo(chats[0])
}

// SearchResult is one hit from Telegram's public search.
type SearchResult struct {
	ID       int64  `json:"id"`
	Type     string `json:"type"`
	Title    string `json:"title"`
	Username string `json:"username,omitempty"`
	Members  int    `json:"members,omitempty"`
	Verified bool   `json:"verified,omitempty"`
	Scam     bool   `json:"scam,omitempty"`
	Fake     bool   `json:"fake,omitempty"`
}

// SearchPublic runs Telegram's global public search (contacts.search)
// for users, groups and channels matching the query.
func (c *Client) SearchPublic(ctx context.Context, query string, limit int) ([]SearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, fmt.Errorf("query is empty")
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	res, err := c.api.ContactsSearch(ctx, &tg.ContactsSearchRequest{Q: q, Limit: limit})
	if err != nil {
		return nil, err
	}
	out := []SearchResult{}
	for _, u := range res.Users {
		user, ok := u.(*tg.User)
		if !ok {
			continue
		}
		title := strings.TrimSpace(user.FirstName + " " + user.LastName)
		typ := "user"
		if user.Bot {
			typ = "bot"
		}
		out = append(out, SearchResult{
			ID: user.ID, Type: typ, Title: title, Username: user.Username,
			Verified: user.Verified, Scam: user.Scam, Fake: user.Fake,
		})
	}
	for _, ch := range res.Chats {
		switch chat := ch.(type) {
		case *tg.Channel:
			typ := "channel"
			if chat.Megagroup {
				typ = "group"
			}
			out = append(out, SearchResult{
				ID: chat.ID, Type: typ, Title: chat.Title, Username: chat.Username,
				Members: chat.ParticipantsCount, Verified: chat.Verified,
				Scam: chat.Scam, Fake: chat.Fake,
			})
		case *tg.Chat:
			out = append(out, SearchResult{
				ID: chat.ID, Type: "group", Title: chat.Title, Members: chat.ParticipantsCount,
			})
		}
	}
	return out, nil
}

// CreateChannel creates a new broadcast channel owned by the account.
// It returns the new channel's dialog ID and title.
func (c *Client) CreateChannel(ctx context.Context, title, about string) (int64, string, error) {
	upd, err := c.api.ChannelsCreateChannel(ctx, &tg.ChannelsCreateChannelRequest{
		Broadcast: true,
		Title:     title,
		About:     about,
	})
	if err != nil {
		return 0, "", err
	}
	chats := updatesChats(upd)
	if len(chats) == 0 {
		return 0, "", fmt.Errorf("channel created, but Telegram did not report it")
	}
	return chatInfo(chats[0])
}

// PromoteAdmin makes a user (or bot) an administrator of a channel
// with posting, editing, deleting, inviting and add-admins rights —
// the set channel-automation bots typically require.
func (c *Client) PromoteAdmin(ctx context.Context, channelRef, userRef string) error {
	chPeer, err := c.ResolvePeer(ctx, channelRef)
	if err != nil {
		return err
	}
	ch, ok := chPeer.(*tg.InputPeerChannel)
	if !ok {
		return fmt.Errorf("%s is not a channel", channelRef)
	}
	uPeer, err := c.ResolvePeer(ctx, userRef)
	if err != nil {
		return err
	}
	u, ok := uPeer.(*tg.InputPeerUser)
	if !ok {
		return fmt.Errorf("%s is not a user", userRef)
	}
	_, err = c.api.ChannelsEditAdmin(ctx, &tg.ChannelsEditAdminRequest{
		Channel: &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash},
		UserID:  &tg.InputUser{UserID: u.UserID, AccessHash: u.AccessHash},
		AdminRights: tg.ChatAdminRights{
			ChangeInfo:     true,
			PostMessages:   true,
			EditMessages:   true,
			DeleteMessages: true,
			BanUsers:       true,
			InviteUsers:    true,
			PinMessages:    true,
			AddAdmins:      true,
			ManageCall:     true,
			Other:          true,
			ManageTopics:   true,
		},
	})
	return err
}

// SetAdminRights sets a channel admin's rights explicitly: posting,
// editing, deleting and inviting always on; add-admins controlled by
// addAdmins.
func (c *Client) SetAdminRights(ctx context.Context, channelRef, userRef string, addAdmins bool) error {
	chPeer, err := c.ResolvePeer(ctx, channelRef)
	if err != nil {
		return err
	}
	ch, ok := chPeer.(*tg.InputPeerChannel)
	if !ok {
		return fmt.Errorf("%s is not a channel", channelRef)
	}
	uPeer, err := c.ResolvePeer(ctx, userRef)
	if err != nil {
		return err
	}
	u, ok := uPeer.(*tg.InputPeerUser)
	if !ok {
		return fmt.Errorf("%s is not a user", userRef)
	}
	_, err = c.api.ChannelsEditAdmin(ctx, &tg.ChannelsEditAdminRequest{
		Channel: &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash},
		UserID:  &tg.InputUser{UserID: u.UserID, AccessHash: u.AccessHash},
		AdminRights: tg.ChatAdminRights{
			ChangeInfo:     true,
			PostMessages:   true,
			EditMessages:   true,
			DeleteMessages: true,
			InviteUsers:    true,
			AddAdmins:      addAdmins,
		},
	})
	return err
}

// DemoteAdmin removes a user's admin rights in a channel.
func (c *Client) DemoteAdmin(ctx context.Context, channelRef, userRef string) error {
	chPeer, err := c.ResolvePeer(ctx, channelRef)
	if err != nil {
		return err
	}
	ch, ok := chPeer.(*tg.InputPeerChannel)
	if !ok {
		return fmt.Errorf("%s is not a channel", channelRef)
	}
	uPeer, err := c.ResolvePeer(ctx, userRef)
	if err != nil {
		return err
	}
	u, ok := uPeer.(*tg.InputPeerUser)
	if !ok {
		return fmt.Errorf("%s is not a user", userRef)
	}
	_, err = c.api.ChannelsEditAdmin(ctx, &tg.ChannelsEditAdminRequest{
		Channel:     &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash},
		UserID:      &tg.InputUser{UserID: u.UserID, AccessHash: u.AccessHash},
		AdminRights: tg.ChatAdminRights{},
	})
	return err
}

// ChannelAdmins lists a channel's administrators as "id username name"
// lines.
func (c *Client) ChannelAdmins(ctx context.Context, channelRef string) ([]string, error) {
	chPeer, err := c.ResolvePeer(ctx, channelRef)
	if err != nil {
		return nil, err
	}
	ch, ok := chPeer.(*tg.InputPeerChannel)
	if !ok {
		return nil, fmt.Errorf("%s is not a channel", channelRef)
	}
	res, err := c.api.ChannelsGetParticipants(ctx, &tg.ChannelsGetParticipantsRequest{
		Channel: &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash},
		Filter:  &tg.ChannelParticipantsAdmins{},
		Limit:   100,
	})
	if err != nil {
		return nil, err
	}
	part, ok := res.(*tg.ChannelsChannelParticipants)
	if !ok {
		return nil, fmt.Errorf("unexpected participants result: %T", res)
	}
	users := map[int64]*tg.User{}
	for _, u := range part.Users {
		if user, ok := u.(*tg.User); ok {
			users[user.ID] = user
		}
	}
	var out []string
	for _, p := range part.Participants {
		var uid int64
		role := "admin"
		switch v := p.(type) {
		case *tg.ChannelParticipantCreator:
			uid, role = v.UserID, "creator"
		case *tg.ChannelParticipantAdmin:
			uid = v.UserID
		default:
			continue
		}
		name := ""
		if u := users[uid]; u != nil {
			name = strings.TrimSpace(u.FirstName + " " + u.LastName)
			if u.Username != "" {
				name += " @" + u.Username
			}
			if u.Bot {
				name += " [bot]"
			}
		}
		out = append(out, fmt.Sprintf("%d %s %s", uid, role, name))
	}
	return out, nil
}

// CallbackAnswer is a bot's answer to an inline-button press: an
// optional toast/alert message and an optional URL to open.
type CallbackAnswer struct {
	Alert     bool   `json:"alert"`
	Message   string `json:"message,omitempty"`
	URL       string `json:"url,omitempty"`
	CacheTime int    `json:"cache_time,omitempty"`
	NativeUI  bool   `json:"native_ui,omitempty"`
}

// callbackAnswerFromTG converts the MTProto callback answer into the
// JSON-friendly CallbackAnswer.
func callbackAnswerFromTG(res *tg.MessagesBotCallbackAnswer) *CallbackAnswer {
	if res == nil {
		return &CallbackAnswer{}
	}
	return &CallbackAnswer{
		Alert:     res.Alert,
		Message:   res.Message,
		URL:       res.URL,
		CacheTime: res.CacheTime,
		NativeUI:  res.NativeUI,
	}
}

// DecodeCallbackData turns a button's callback data as given by a
// caller — base64 (Button.DataBase64, exact bytes) or plain text
// (Button.DataText) — back into the raw bytes ClickCallback sends.
// Exactly one of the two must be set.
func DecodeCallbackData(dataBase64, dataText string) ([]byte, error) {
	dataBase64 = strings.TrimSpace(dataBase64)
	if dataBase64 != "" && dataText != "" {
		return nil, fmt.Errorf("give only one of data_base64 and data_text")
	}
	if dataBase64 != "" {
		data, err := base64.StdEncoding.DecodeString(dataBase64)
		if err != nil {
			return nil, fmt.Errorf("invalid data_base64: %w", err)
		}
		if len(data) == 0 {
			return nil, fmt.Errorf("callback data is empty")
		}
		return data, nil
	}
	if dataText != "" {
		return []byte(dataText), nil
	}
	return nil, fmt.Errorf("callback data is required (data_base64 or data_text)")
}

// ClickCallback presses an inline callback button on a bot message:
// it sends the button's exact callback data (as carried in
// Button.DataBase64 from a read/export) for message msgID in the given
// chat and returns the bot's answer. The bot's follow-up, if any,
// arrives as a new or edited message in the chat.
func (c *Client) ClickCallback(ctx context.Context, peer string, msgID int, data []byte) (*CallbackAnswer, error) {
	if msgID <= 0 {
		return nil, fmt.Errorf("message ID must be positive")
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("callback data is empty")
	}
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return nil, err
	}
	res, err := c.api.MessagesGetBotCallbackAnswer(ctx, &tg.MessagesGetBotCallbackAnswerRequest{
		Peer:  inputPeer,
		MsgID: msgID,
		Data:  data,
	})
	if err != nil {
		return nil, err
	}
	return callbackAnswerFromTG(res), nil
}

// chatInfo returns a chat's dialog ID and title.
func chatInfo(chat tg.ChatClass) (int64, string, error) {
	switch c := chat.(type) {
	case *tg.Chat:
		return c.ID, c.Title, nil
	case *tg.Channel:
		return c.ID, c.Title, nil
	case *tg.ChatForbidden:
		return c.ID, c.Title, nil
	case *tg.ChannelForbidden:
		return c.ID, c.Title, nil
	default:
		return 0, "", fmt.Errorf("unexpected chat type: %T", chat)
	}
}

// updatesChats extracts the chats carried by an Updates result.
func updatesChats(upd tg.UpdatesClass) []tg.ChatClass {
	switch u := upd.(type) {
	case *tg.Updates:
		return u.Chats
	case *tg.UpdatesCombined:
		return u.Chats
	default:
		return nil
	}
}

// ResolvePeer resolves a username, phone number, deep link or numeric
// chat ID to an input peer usable by raw API calls.
func (c *Client) ResolvePeer(ctx context.Context, target string) (tg.InputPeerClass, error) {
	sender := message.NewSender(c.api)
	target = strings.TrimSpace(target)
	// "me" is Saved Messages: the account talking to itself. No
	// dialog lookup is needed for it.
	switch strings.ToLower(target) {
	case "me", "self", "saved", "saved messages":
		return &tg.InputPeerSelf{}, nil
	}
	if strings.HasPrefix(target, "+") {
		return sender.ResolvePhone(target).AsInputPeer(ctx)
	}
	if id, err := strconv.ParseInt(target, 10, 64); err == nil {
		return c.resolveByID(ctx, id)
	}
	return sender.Resolve(resolveTarget(target)).AsInputPeer(ctx)
}

// resolveByID resolves a numeric chat ID from the dialog list, where
// the access hash is known. A bare number is otherwise treated as a
// phone number by the sender resolver, so IDs need this path. It
// pages the whole dialog list, so IDs beyond the first 100 dialogs
// resolve too.
func (c *Client) resolveByID(ctx context.Context, id int64) (tg.InputPeerClass, error) {
	dialogs, _, err := c.allDialogs(ctx, 0)
	if err != nil {
		return nil, err
	}
	for _, d := range dialogs {
		if d.ID == id && d.peer != nil {
			return d.peer, nil
		}
	}
	return nil, fmt.Errorf("chat %d is not in the dialog list", id)
}

// resolveTarget strips a leading @ and the t.me/ prefix.
func resolveTarget(target string) string {
	target = strings.TrimSpace(target)
	target = strings.TrimPrefix(target, "@")
	target = strings.TrimPrefix(target, "https://t.me/")
	target = strings.TrimPrefix(target, "http://t.me/")
	target = strings.TrimPrefix(target, "t.me/")
	return target
}

func extractSentMessageID(upd tg.UpdatesClass) int {
	var list []tg.UpdateClass
	switch u := upd.(type) {
	case *tg.Updates:
		list = u.Updates
	case *tg.UpdatesCombined:
		list = u.Updates
	default:
		return 0
	}
	for _, e := range list {
		switch m := e.(type) {
		case *tg.UpdateNewMessage:
			if msg, ok := m.Message.(*tg.Message); ok {
				return msg.ID
			}
		case *tg.UpdateNewChannelMessage:
			if msg, ok := m.Message.(*tg.Message); ok {
				return msg.ID
			}
		}
	}
	return 0
}

func peerID(p tg.PeerClass) int64 {
	switch v := p.(type) {
	case *tg.PeerUser:
		return v.UserID
	case *tg.PeerChat:
		return v.ChatID
	case *tg.PeerChannel:
		return v.ChannelID
	default:
		return 0
	}
}

func userDisplayName(u *tg.User) string {
	name := strings.TrimSpace(strings.TrimSpace(u.FirstName) + " " + strings.TrimSpace(u.LastName))
	if name == "" {
		name = u.Username
	}
	return name
}
