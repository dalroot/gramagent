// Package client wraps the gotd MTProto client with the operations
// GramAgent needs: authorization status, dialogs, history, sending.
//
// All methods require a started client (see Client.Start) and an
// authorized session, except Status, which reports the authorization
// state itself.
package client

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/message"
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
		// Resolver from the user proxy setting (see proxy.go). With
		// type "none" this is exactly the old wiring: Plain dialling
		// through the proxy from the environment. A direct MTProto
		// dial is killed by this environment's egress after the
		// handshake, so the proxy is the only working path here.
		Resolver: resolver,
		Device: telegram.DeviceConfig{
			DeviceModel:    "GramAgent",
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
}

// Message is one message from a chat history.
type Message struct {
	ID      int    `json:"id"`
	Date    int64  `json:"date"`
	Text    string `json:"text,omitempty"`
	Out     bool   `json:"out"`
	FromID  int64  `json:"from_id,omitempty"`
	ChatID  int64  `json:"chat_id"`
	ReplyTo int    `json:"reply_to,omitempty"`
}

// Dialogs lists the most recent dialogs, newest first.
func (c *Client) Dialogs(ctx context.Context, limit int) ([]Dialog, error) {
	if limit <= 0 {
		limit = 20
	}
	res, err := c.api.MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{
		Limit:      limit,
		OffsetPeer: &tg.InputPeerEmpty{},
	})
	if err != nil {
		return nil, err
	}
	return parseDialogs(res), nil
}

func parseDialogs(res tg.MessagesDialogsClass) []Dialog {
	var dialogs []tg.DialogClass
	var msgs []tg.MessageClass
	var chats []tg.ChatClass
	var users []tg.UserClass

	switch v := res.(type) {
	case *tg.MessagesDialogs:
		dialogs, msgs, chats, users = v.Dialogs, v.Messages, v.Chats, v.Users
	case *tg.MessagesDialogsSlice:
		dialogs, msgs, chats, users = v.Dialogs, v.Messages, v.Chats, v.Users
	default:
		return nil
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
	for _, m := range msgs {
		if msg, ok := m.(*tg.Message); ok {
			lastByID[msg.ID] = msg
		}
	}

	out := make([]Dialog, 0, len(dialogs))
	for _, d := range dialogs {
		dlg, ok := d.(*tg.Dialog)
		if !ok {
			continue
		}
		item := Dialog{
			Unread:        dlg.UnreadCount,
			LastMessageID: dlg.TopMessage,
		}
		switch peer := dlg.Peer.(type) {
		case *tg.PeerUser:
			item.Type = "user"
			item.ID = peer.UserID
			if u := usersByID[peer.UserID]; u != nil {
				item.Title = userDisplayName(u)
				item.Username = u.Username
				if u.Bot {
					item.Type = "bot"
				}
			}
		case *tg.PeerChat:
			item.Type = "chat"
			item.ID = peer.ChatID
			if ch, ok := chatsByID[peer.ChatID].(*tg.Chat); ok {
				item.Title = ch.Title
			}
		case *tg.PeerChannel:
			item.Type = "channel"
			item.ID = peer.ChannelID
			if ch, ok := chatsByID[peer.ChannelID].(*tg.Channel); ok {
				item.Title = ch.Title
				item.Username = ch.Username
			}
		default:
			continue
		}
		if last := lastByID[dlg.TopMessage]; last != nil {
			item.LastMessageText = last.Message
			item.LastMessageDate = int64(last.Date)
		}
		out = append(out, item)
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
	res, err := c.api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
		Peer:     inputPeer,
		Limit:    limit,
		OffsetID: offsetID,
	})
	if err != nil {
		return nil, err
	}
	msgs := parseMessages(res)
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
	out := make([]Message, 0, len(msgs))
	for _, m := range msgs {
		msg, ok := m.(*tg.Message)
		if !ok {
			continue
		}
		item := Message{
			ID:     msg.ID,
			Date:   int64(msg.Date),
			Text:   msg.Message,
			Out:    msg.Out,
			FromID: peerID(msg.FromID),
			ChatID: peerID(msg.PeerID),
		}
		if h, ok := msg.ReplyTo.(*tg.MessageReplyHeader); ok {
			item.ReplyTo = h.ReplyToMsgID
		}
		out = append(out, item)
	}
	return out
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
		opts = []styling.StyledTextOption{styling.Plain(caption)}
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
// phone number by the sender resolver, so IDs need this path.
func (c *Client) resolveByID(ctx context.Context, id int64) (tg.InputPeerClass, error) {
	res, err := c.api.MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{
		Limit:      100,
		OffsetPeer: &tg.InputPeerEmpty{},
	})
	if err != nil {
		return nil, err
	}
	var users []tg.UserClass
	var chats []tg.ChatClass
	switch v := res.(type) {
	case *tg.MessagesDialogs:
		users, chats = v.Users, v.Chats
	case *tg.MessagesDialogsSlice:
		users, chats = v.Users, v.Chats
	default:
		return nil, fmt.Errorf("chat %d is not in the dialog list", id)
	}
	for _, u := range users {
		if user, ok := u.(*tg.User); ok && user.ID == id {
			return &tg.InputPeerUser{UserID: user.ID, AccessHash: user.AccessHash}, nil
		}
	}
	for _, ch := range chats {
		switch chat := ch.(type) {
		case *tg.Chat:
			if chat.ID == id {
				return &tg.InputPeerChat{ChatID: chat.ID}, nil
			}
		case *tg.Channel:
			if chat.ID == id {
				return &tg.InputPeerChannel{ChannelID: chat.ID, AccessHash: chat.AccessHash}, nil
			}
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
