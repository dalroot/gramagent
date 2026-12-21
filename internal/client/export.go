package client

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/gotd/td/tg"
)

// ExportFormat selects what an official-style chat export produces.
type ExportFormat string

const (
	// ExportJSON writes result.json only (machine-readable JSON).
	ExportJSON ExportFormat = "json"
	// ExportHTML writes messages.html only (human-readable HTML).
	ExportHTML ExportFormat = "html"
	// ExportBoth writes both result.json and messages.html.
	ExportBoth ExportFormat = "both"
	// ExportLegacy writes the old GramAgent JSON array (one file).
	ExportLegacy ExportFormat = "legacy"
)

// ExportOptions mirrors the Telegram Desktop "Export chat history"
// dialog: format, date range, selectable media types and a per-file
// size limit. A nil Media map means all media types are included;
// SizeLimit 0 means no limit.
type ExportOptions struct {
	Format    ExportFormat
	From      time.Time // zero = from the oldest message
	To        time.Time // zero = up to the present
	Media     map[string]bool
	SizeLimit int64 // bytes; 0 = unlimited
	Max       int
	OutDir    string
}

// Media categories, named like the Desktop dialog options.
const (
	mediaPhotos   = "photos"
	mediaVideos   = "videos"
	mediaVoice    = "voice"
	mediaRound    = "round"
	mediaStickers = "stickers"
	mediaGIFs     = "gifs"
	mediaFiles    = "files"
)

// ExportReport describes a finished official-style export.
type ExportReport struct {
	ChatName     string `json:"chat_name"`
	ChatType     string `json:"chat_type"`
	MessageCount int    `json:"message_count"`
	MediaFiles   int    `json:"media_files"`
	MediaSkipped int    `json:"media_skipped"`
	ResultJSON   string `json:"result_json,omitempty"`
	MessagesHTML string `json:"messages_html,omitempty"`
	Dir          string `json:"dir"`
}

// ExportChat is the single Chat object a single-chat export writes as
// result.json, following the official Telegram Data Export Schema
// (core.telegram.org/import-export).
type ExportChat struct {
	ID       int64           `json:"id"`
	Name     string          `json:"name"`
	Type     string          `json:"type"`
	Messages []ExportMessage `json:"messages"`
}

// ExportEntity is one MessageEntity of the official schema. URL is
// kept for HTML rendering (text_link / mention_name) and is not part
// of the JSON output.
type ExportEntity struct {
	Type string `json:"type"`
	Text string `json:"text"`
	URL  string `json:"-"`
}

// ExportContact is a shared contact (contact_information).
type ExportContact struct {
	FirstName   string `json:"first_name"`
	LastName    string `json:"last_name"`
	PhoneNumber string `json:"phone_number"`
}

// ExportLocation is a shared location (location_information).
type ExportLocation struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// ExportPollAnswer is one answer of a poll.
type ExportPollAnswer struct {
	Text   string `json:"text"`
	Voters int    `json:"voters"`
	Chosen string `json:"chosen"`
}

// ExportPoll is a Telegram poll.
type ExportPoll struct {
	Question    string             `json:"question"`
	Closed      string             `json:"closed"`
	TotalVoters int                `json:"total_voters"`
	Answers     []ExportPollAnswer `json:"answers"`
}

// ExportInvoice is invoice_information.
type ExportInvoice struct {
	Title            string `json:"title"`
	Description      string `json:"description"`
	Amount           int64  `json:"amount"`
	Currency         string `json:"currency"`
	ReceiptMessageID int    `json:"receipt_message_id,omitempty"`
}

// ExportMessage is one Message of the official schema. Field order
// follows the schema document. date_unixtime, width and height are
// strings in the official format, not numbers.
type ExportMessage struct {
	ID                        int             `json:"id"`
	Type                      string          `json:"type"`
	Action                    string          `json:"action,omitempty"`
	Date                      string          `json:"date"`
	DateUnixtime              string          `json:"date_unixtime"`
	From                      string          `json:"from,omitempty"`
	FromID                    string          `json:"from_id,omitempty"`
	Edited                    string          `json:"edited,omitempty"`
	EditedUnixtime            string          `json:"edited_unixtime,omitempty"`
	ReplyToMessageID          int             `json:"reply_to_message_id,omitempty"`
	Text                      any             `json:"text"`
	TextEntities              []ExportEntity  `json:"text_entities"`
	Members                   []string        `json:"members,omitempty"`
	Actor                     string          `json:"actor,omitempty"`
	ActorID                   string          `json:"actor_id,omitempty"`
	Photo                     string          `json:"photo,omitempty"`
	Width                     string          `json:"width,omitempty"`
	Height                    string          `json:"height,omitempty"`
	File                      string          `json:"file,omitempty"`
	Thumbnail                 string          `json:"thumbnail,omitempty"`
	Title                     string          `json:"title,omitempty"`
	Inviter                   string          `json:"inviter,omitempty"`
	MessageID                 int             `json:"message_id,omitempty"`
	Score                     int             `json:"score,omitempty"`
	DurationSeconds           int             `json:"duration_seconds,omitempty"`
	SelfDestructPeriodSeconds int             `json:"self_destruct_period_seconds,omitempty"`
	Amount                    int64           `json:"amount,omitempty"`
	Currency                  string          `json:"currency,omitempty"`
	DiscardReason             string          `json:"discard_reason,omitempty"`
	Period                    int             `json:"period,omitempty"`
	ScheduleDate              int             `json:"schedule_date,omitempty"`
	Emoticon                  string          `json:"emoticon,omitempty"`
	Cost                      int64           `json:"cost,omitempty"`
	Months                    int             `json:"months,omitempty"`
	NewTitle                  string          `json:"new_title,omitempty"`
	NewIconEmojiID            string          `json:"new_icon_emoji_id,omitempty"`
	ButtonID                  int             `json:"button_id,omitempty"`
	PeerID                    int64           `json:"peer_id,omitempty"`
	GameMessageID             int             `json:"game_message_id,omitempty"`
	InvoiceMessageID          int             `json:"invoice_message_id,omitempty"`
	Recurring                 string          `json:"recurring,omitempty"`
	Values                    []string        `json:"values,omitempty"`
	ToID                      int64           `json:"to_id,omitempty"`
	To                        string          `json:"to,omitempty"`
	Distance                  int             `json:"distance,omitempty"`
	InformationText           string          `json:"information_text,omitempty"`
	ReasonAppID               int64           `json:"reason_app_id,omitempty"`
	ReasonAppName             string          `json:"reason_app_name,omitempty"`
	ReasonDomain              string          `json:"reason_domain,omitempty"`
	ForwardedFrom             string          `json:"forwarded_from,omitempty"`
	SavedFrom                 string          `json:"saved_from,omitempty"`
	ViaBot                    string          `json:"via_bot,omitempty"`
	Author                    string          `json:"author,omitempty"`
	MediaType                 string          `json:"media_type,omitempty"`
	StickerEmoji              string          `json:"sticker_emoji,omitempty"`
	Performer                 string          `json:"performer,omitempty"`
	MimeType                  string          `json:"mime_type,omitempty"`
	ContactInformation        *ExportContact  `json:"contact_information,omitempty"`
	ContactVCard              string          `json:"contact_vcard,omitempty"`
	LocationInformation       *ExportLocation `json:"location_information,omitempty"`
	LiveLocationPeriodSeconds int             `json:"live_location_period_seconds,omitempty"`
	PlaceName                 string          `json:"place_name,omitempty"`
	Address                   string          `json:"address,omitempty"`
	GameTitle                 string          `json:"game_title,omitempty"`
	GameDescription           string          `json:"game_description,omitempty"`
	GameLink                  string          `json:"game_link,omitempty"`
	InvoiceInformation        *ExportInvoice  `json:"invoice_information,omitempty"`
	Poll                      *ExportPoll     `json:"poll,omitempty"`
	// Buttons is a GramAgent extension to the official schema: inline
	// keyboard buttons with their callback data (base64), which the
	// official Desktop export drops.
	Buttons [][]Button `json:"buttons,omitempty"`
}

// exportMediaWarning strings are the official descriptions Desktop
// uses when a file is not downloaded.
const (
	warnUnavailable = "Unavailable, please try again later."
	warnTooBig      = "Exceeds maximum size, change data exporting settings to download."
	warnNotIncluded = "Not included, change data exporting settings to download."
)

// exporter holds the state of one official-style export run.
type exporter struct {
	c          *Client
	opts       ExportOptions
	peer       tg.InputPeerClass
	users      map[int64]*tg.User
	chats      map[int64]tg.ChatClass
	chatID     int64
	chatName   string
	chatType   string
	public     bool
	counters   map[string]int
	usedNames  map[string]bool
	mediaFiles int
	mediaSkip  int
}

// ExportChatOfficial exports one chat in the official Telegram Desktop
// format: result.json (single Chat object) and/or messages.html, with
// media in the official subfolders. Format "legacy" is handled by the
// caller (old array export) and is rejected here.
func (c *Client) ExportChatOfficial(ctx context.Context, peer string, opts ExportOptions) (ExportReport, error) {
	if opts.Format == ExportLegacy {
		return ExportReport{}, fmt.Errorf("legacy format is handled by the old export path")
	}
	if opts.Format != ExportJSON && opts.Format != ExportHTML && opts.Format != ExportBoth {
		return ExportReport{}, fmt.Errorf("unknown format %q (want json, html or both)", opts.Format)
	}
	if strings.TrimSpace(opts.OutDir) == "" {
		return ExportReport{}, fmt.Errorf("output directory is required")
	}
	raw, users, chats, inputPeer, err := c.fetchExportHistory(ctx, peer, opts)
	if err != nil {
		return ExportReport{}, err
	}
	e := &exporter{
		c: c, opts: opts, peer: inputPeer,
		users: users, chats: chats,
		counters:  map[string]int{},
		usedNames: map[string]bool{},
	}
	e.chatID, e.chatName, e.chatType, e.public = e.chatInfo(inputPeer)
	// Official rule: a public group/channel export contains only the
	// requester's own messages.
	msgs := make([]ExportMessage, 0, len(raw))
	skipped := 0
	for i, m := range raw {
		if e.public {
			if msg, ok := m.(*tg.Message); ok && !msg.Out {
				skipped++
				continue
			}
			if _, ok := m.(*tg.MessageService); ok {
				// Service messages carry no sender; Desktop keeps
				// them out of a public export the same way.
				skipped++
				continue
			}
		}
		em, err := e.convert(ctx, m)
		if err != nil {
			return ExportReport{}, fmt.Errorf("message %d: %w", messageIDOf(m), err)
		}
		msgs = append(msgs, em)
		if (i+1)%200 == 0 {
			fmt.Fprintf(os.Stderr, "gramagent: export %d/%d messages\r", i+1, len(raw))
		}
	}
	if len(raw) >= 200 {
		fmt.Fprintln(os.Stderr)
	}
	chat := ExportChat{ID: e.chatID, Name: e.chatName, Type: e.chatType, Messages: msgs}
	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return ExportReport{}, err
	}
	rep := ExportReport{
		ChatName: e.chatName, ChatType: e.chatType,
		MessageCount: len(msgs), MediaFiles: e.mediaFiles, MediaSkipped: e.mediaSkip,
		Dir: opts.OutDir,
	}
	if opts.Format == ExportJSON || opts.Format == ExportBoth {
		data, err := json.MarshalIndent(chat, "", "  ")
		if err != nil {
			return ExportReport{}, err
		}
		rep.ResultJSON = filepath.Join(opts.OutDir, "result.json")
		if err := os.WriteFile(rep.ResultJSON, data, 0o600); err != nil {
			return ExportReport{}, err
		}
	}
	if opts.Format == ExportHTML || opts.Format == ExportBoth {
		rep.MessagesHTML = filepath.Join(opts.OutDir, "messages.html")
		if err := e.writeHTML(chat, rep.MessagesHTML); err != nil {
			return ExportReport{}, err
		}
	}
	_ = skipped
	return rep, nil
}

// messageIDOf returns the ID of a raw history item.
func messageIDOf(m tg.MessageClass) int {
	switch v := m.(type) {
	case *tg.Message:
		return v.ID
	case *tg.MessageService:
		return v.ID
	default:
		return 0
	}
}

// fetchExportHistory pages a chat's history newest-first (like
// ExportHistory) but keeps raw messages — including service messages —
// plus the users and chats maps the results carry. It returns the
// messages oldest-first, filtered to the requested date range and
// max count.
func (c *Client) fetchExportHistory(ctx context.Context, peer string, opts ExportOptions) ([]tg.MessageClass, map[int64]*tg.User, map[int64]tg.ChatClass, tg.InputPeerClass, error) {
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	users := map[int64]*tg.User{}
	chats := map[int64]tg.ChatClass{}
	var all []tg.MessageClass
	offsetID := 0
	fromUnix := int64(0)
	if !opts.From.IsZero() {
		fromUnix = opts.From.Unix()
	}
	toUnix := int64(0)
	if !opts.To.IsZero() {
		toUnix = opts.To.Unix()
	}
	for {
		limit := 100
		if opts.Max > 0 && opts.Max-len(all) < limit {
			limit = opts.Max - len(all)
		}
		res, err := c.api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
			Peer:     inputPeer,
			Limit:    limit,
			OffsetID: offsetID,
		})
		if err != nil {
			return nil, nil, nil, nil, err
		}
		msgs, rus, rch := splitHistoryResult(res)
		for _, u := range rus {
			if user, ok := u.(*tg.User); ok {
				users[user.ID] = user
			}
		}
		for _, ch := range rch {
			chats[chatIDOf(ch)] = ch
		}
		if len(msgs) == 0 {
			break
		}
		oldest := int64(1 << 62)
		for _, m := range msgs {
			if d := messageDateOf(m); d < oldest {
				oldest = d
			}
		}
		all = append(all, msgs...)
		offsetID = messageIDOf(msgs[len(msgs)-1])
		// MarkRead routes channels to channels.readHistory; a plain
		// messages.readHistory is wrong for channel peers.
		_ = c.MarkRead(ctx, inputPeer, maxMessageID(msgs))
		if opts.Max > 0 && len(all) >= opts.Max {
			break
		}
		if len(msgs) < limit {
			break
		}
		if fromUnix > 0 && oldest < fromUnix {
			break
		}
	}
	// Filter to the date range, then reverse to chronological order.
	filtered := all[:0]
	for _, m := range all {
		d := messageDateOf(m)
		if fromUnix > 0 && d < fromUnix {
			continue
		}
		if toUnix > 0 && d > toUnix {
			continue
		}
		filtered = append(filtered, m)
	}
	for i, j := 0, len(filtered)-1; i < j; i, j = i+1, j-1 {
		filtered[i], filtered[j] = filtered[j], filtered[i]
	}
	return filtered, users, chats, inputPeer, nil
}

// splitHistoryResult splits a getHistory result into its messages,
// users and chats (all three result shapes carry them).
func splitHistoryResult(res tg.MessagesMessagesClass) ([]tg.MessageClass, []tg.UserClass, []tg.ChatClass) {
	switch v := res.(type) {
	case *tg.MessagesMessages:
		return v.Messages, v.Users, v.Chats
	case *tg.MessagesMessagesSlice:
		return v.Messages, v.Users, v.Chats
	case *tg.MessagesChannelMessages:
		return v.Messages, v.Users, v.Chats
	default:
		return nil, nil, nil
	}
}

// messageDateOf returns the unix date of a raw history item.
func messageDateOf(m tg.MessageClass) int64 {
	switch v := m.(type) {
	case *tg.Message:
		return int64(v.Date)
	case *tg.MessageService:
		return int64(v.Date)
	default:
		return 0
	}
}

// maxMessageID returns the largest message ID in a page.
func maxMessageID(msgs []tg.MessageClass) int {
	max := 0
	for _, m := range msgs {
		if id := messageIDOf(m); id > max {
			max = id
		}
	}
	return max
}

// chatIDOf returns the ID of a chat object.
func chatIDOf(ch tg.ChatClass) int64 {
	switch v := ch.(type) {
	case *tg.Chat:
		return v.ID
	case *tg.Channel:
		return v.ID
	case *tg.ChatForbidden:
		return v.ID
	case *tg.ChannelForbidden:
		return v.ID
	default:
		return 0
	}
}

// chatInfo resolves the exported chat's id, display name, official
// type and whether it is public (username set).
func (e *exporter) chatInfo(inputPeer tg.InputPeerClass) (id int64, name, typ string, public bool) {
	switch p := inputPeer.(type) {
	case *tg.InputPeerSelf:
		// Saved Messages: the account itself. Find the self user in
		// the history users map for its id.
		for _, u := range e.users {
			if u.Self {
				return u.ID, "Saved Messages", "saved_messages", false
			}
		}
		return 0, "Saved Messages", "saved_messages", false
	case *tg.InputPeerUser:
		if u, ok := e.users[p.UserID]; ok {
			return p.UserID, displayName(u), chatTypeOfUser(u), false
		}
		return p.UserID, "", "personal_chat", false
	case *tg.InputPeerChat:
		if ch, ok := e.chats[p.ChatID]; ok {
			if c, ok := ch.(*tg.Chat); ok {
				return p.ChatID, c.Title, "private_group", false
			}
		}
		return p.ChatID, "", "private_group", false
	case *tg.InputPeerChannel:
		if ch, ok := e.chats[p.ChannelID]; ok {
			if c, ok := ch.(*tg.Channel); ok {
				public := c.Username != ""
				if c.Megagroup {
					if public {
						return p.ChannelID, c.Title, "public_supergroup", true
					}
					return p.ChannelID, c.Title, "private_supergroup", false
				}
				if public {
					return p.ChannelID, c.Title, "public_channel", true
				}
				return p.ChannelID, c.Title, "private_channel", false
			}
		}
		return p.ChannelID, "", "private_channel", false
	default:
		return 0, "", "personal_chat", false
	}
}

// chatTypeOfUser maps a user to personal_chat or bot_chat.
func chatTypeOfUser(u *tg.User) string {
	if u.Bot {
		return "bot_chat"
	}
	return "personal_chat"
}

// displayName renders a user's display name: first + last name,
// falling back to username, then "Deleted Account".
func displayName(u *tg.User) string {
	name := strings.TrimSpace(strings.TrimSpace(u.FirstName) + " " + strings.TrimSpace(u.LastName))
	if name != "" {
		return name
	}
	if u.Username != "" {
		return u.Username
	}
	if u.Deleted {
		return "Deleted Account"
	}
	return "Unknown"
}

// fromIDString renders a peer as the official from_id ("user123",
// "channel123", "chat123").
func fromIDString(peer tg.PeerClass) string {
	switch p := peer.(type) {
	case *tg.PeerUser:
		return "user" + strconv.FormatInt(p.UserID, 10)
	case *tg.PeerChat:
		return "chat" + strconv.FormatInt(p.ChatID, 10)
	case *tg.PeerChannel:
		return "channel" + strconv.FormatInt(p.ChannelID, 10)
	default:
		return ""
	}
}

// peerIDNum returns the numeric ID of a peer.
func peerIDNum(peer tg.PeerClass) int64 {
	switch p := peer.(type) {
	case *tg.PeerUser:
		return p.UserID
	case *tg.PeerChat:
		return p.ChatID
	case *tg.PeerChannel:
		return p.ChannelID
	default:
		return 0
	}
}

// senderName resolves a message sender's display name and from_id.
func (e *exporter) senderName(msg *tg.Message) (string, string) {
	if msg.FromID == nil {
		return e.inferSender(msg.Out)
	}
	id := peerIDNum(msg.FromID)
	switch msg.FromID.(type) {
	case *tg.PeerUser:
		if u, ok := e.users[id]; ok {
			return displayName(u), fromIDString(msg.FromID)
		}
	case *tg.PeerChannel:
		if ch, ok := e.chats[id]; ok {
			if c, ok := ch.(*tg.Channel); ok {
				return c.Title, fromIDString(msg.FromID)
			}
		}
	case *tg.PeerChat:
		if ch, ok := e.chats[id]; ok {
			if c, ok := ch.(*tg.Chat); ok {
				return c.Title, fromIDString(msg.FromID)
			}
		}
	}
	return "", fromIDString(msg.FromID)
}

// inferSender resolves the sender of a message with no from_id.
// Telegram omits from_id in private chats: the sender is the peer
// (incoming) or the account owner (outgoing). A channel post with no
// from_id is the channel itself.
func (e *exporter) inferSender(out bool) (string, string) {
	switch e.chatType {
	case "personal_chat", "bot_chat":
		if out {
			for _, u := range e.users {
				if u.Self {
					return displayName(u), "user" + strconv.FormatInt(u.ID, 10)
				}
			}
			return "", ""
		}
		return e.chatName, "user" + strconv.FormatInt(e.chatID, 10)
	default:
		return e.chatName, "channel" + strconv.FormatInt(e.chatID, 10)
	}
}

// isoDate renders a unix timestamp like the official export
// ("2023-09-03T17:05:43", exporter-local time, no zone suffix).
func isoDate(unix int64) string {
	return time.Unix(unix, 0).Format("2006-01-02T15:04:05")
}

// splitTextEntities splits message text by its entities (Telegram
// entity offsets are UTF-16 code units). It returns the official
// `text` value (a plain string when there are no entities, otherwise
// an array of strings and {type, text} objects with plain segments
// unwrapped) and the full `text_entities` array (plain segments kept
// as {type:"plain"} entities).
func splitTextEntities(text string, entities []tg.MessageEntityClass) (any, []ExportEntity) {
	u16 := utf16.Encode([]rune(text))
	type seg struct {
		typ string
		off int
		end int
		url string
	}
	// Sort entities by offset; clip overlaps to keep segments sequential.
	ents := make([]tg.MessageEntityClass, 0, len(entities))
	ents = append(ents, entities...)
	sort.SliceStable(ents, func(i, j int) bool {
		return entityOffset(ents[i]) < entityOffset(ents[j])
	})
	segments := []seg{}
	cursor := 0
	hadEntity := false
	for _, ent := range ents {
		off, ln := entityOffset(ent), entityLength(ent)
		if ln <= 0 || off < 0 || off >= len(u16) {
			continue
		}
		end := off + ln
		if end > len(u16) {
			end = len(u16)
		}
		if off < cursor {
			// Overlapping entity: clip to the uncovered remainder.
			off = cursor
			if off >= end {
				continue
			}
		}
		if off > cursor {
			segments = append(segments, seg{"plain", cursor, off, ""})
		}
		segments = append(segments, seg{entityTypeName(ent), off, end, entityURL(ent)})
		cursor = end
		hadEntity = true
	}
	if cursor < len(u16) {
		segments = append(segments, seg{"plain", cursor, len(u16), ""})
	}
	decode := func(off, end int) string {
		return string(utf16.Decode(u16[off:end]))
	}
	entitiesOut := make([]ExportEntity, 0, len(segments))
	for _, s := range segments {
		entitiesOut = append(entitiesOut, ExportEntity{Type: s.typ, Text: decode(s.off, s.end), URL: s.url})
	}
	if !hadEntity {
		return text, entitiesOut
	}
	textOut := make([]any, 0, len(segments))
	for _, s := range segments {
		if s.typ == "plain" {
			textOut = append(textOut, decode(s.off, s.end))
		} else {
			textOut = append(textOut, ExportEntity{Type: s.typ, Text: decode(s.off, s.end), URL: s.url})
		}
	}
	return textOut, entitiesOut
}

// entityURL returns the link target of a text_link or mention_name
// entity (empty for other entity types).
func entityURL(e tg.MessageEntityClass) string {
	switch v := e.(type) {
	case *tg.MessageEntityTextURL:
		return v.URL
	case *tg.MessageEntityMentionName:
		return "tg://user?id=" + strconv.FormatInt(v.UserID, 10)
	default:
		return ""
	}
}

// entityOffset returns an entity's UTF-16 offset.
func entityOffset(e tg.MessageEntityClass) int {
	switch v := e.(type) {
	case *tg.MessageEntityUnknown:
		return v.Offset
	case *tg.MessageEntityMention:
		return v.Offset
	case *tg.MessageEntityHashtag:
		return v.Offset
	case *tg.MessageEntityBotCommand:
		return v.Offset
	case *tg.MessageEntityURL:
		return v.Offset
	case *tg.MessageEntityEmail:
		return v.Offset
	case *tg.MessageEntityBold:
		return v.Offset
	case *tg.MessageEntityItalic:
		return v.Offset
	case *tg.MessageEntityCode:
		return v.Offset
	case *tg.MessageEntityPre:
		return v.Offset
	case *tg.MessageEntityTextURL:
		return v.Offset
	case *tg.MessageEntityMentionName:
		return v.Offset
	case *tg.MessageEntityPhone:
		return v.Offset
	case *tg.MessageEntityCashtag:
		return v.Offset
	case *tg.MessageEntityUnderline:
		return v.Offset
	case *tg.MessageEntityStrike:
		return v.Offset
	case *tg.MessageEntityBlockquote:
		return v.Offset
	case *tg.MessageEntityBankCard:
		return v.Offset
	case *tg.MessageEntitySpoiler:
		return v.Offset
	case *tg.MessageEntityCustomEmoji:
		return v.Offset
	default:
		return 0
	}
}

// entityLength returns an entity's UTF-16 length.
func entityLength(e tg.MessageEntityClass) int {
	switch v := e.(type) {
	case *tg.MessageEntityUnknown:
		return v.Length
	case *tg.MessageEntityMention:
		return v.Length
	case *tg.MessageEntityHashtag:
		return v.Length
	case *tg.MessageEntityBotCommand:
		return v.Length
	case *tg.MessageEntityURL:
		return v.Length
	case *tg.MessageEntityEmail:
		return v.Length
	case *tg.MessageEntityBold:
		return v.Length
	case *tg.MessageEntityItalic:
		return v.Length
	case *tg.MessageEntityCode:
		return v.Length
	case *tg.MessageEntityPre:
		return v.Length
	case *tg.MessageEntityTextURL:
		return v.Length
	case *tg.MessageEntityMentionName:
		return v.Length
	case *tg.MessageEntityPhone:
		return v.Length
	case *tg.MessageEntityCashtag:
		return v.Length
	case *tg.MessageEntityUnderline:
		return v.Length
	case *tg.MessageEntityStrike:
		return v.Length
	case *tg.MessageEntityBlockquote:
		return v.Length
	case *tg.MessageEntityBankCard:
		return v.Length
	case *tg.MessageEntitySpoiler:
		return v.Length
	case *tg.MessageEntityCustomEmoji:
		return v.Length
	default:
		return 0
	}
}

// entityTypeName maps a gotd entity to the official type name.
func entityTypeName(e tg.MessageEntityClass) string {
	switch e.(type) {
	case *tg.MessageEntityMention:
		return "mention"
	case *tg.MessageEntityHashtag:
		return "hashtag"
	case *tg.MessageEntityBotCommand:
		return "bot_command"
	case *tg.MessageEntityURL:
		return "link"
	case *tg.MessageEntityEmail:
		return "email"
	case *tg.MessageEntityBold:
		return "bold"
	case *tg.MessageEntityItalic:
		return "italic"
	case *tg.MessageEntityCode:
		return "code"
	case *tg.MessageEntityPre:
		return "pre"
	case *tg.MessageEntityTextURL:
		return "text_link"
	case *tg.MessageEntityMentionName:
		return "mention_name"
	case *tg.MessageEntityPhone:
		return "phone"
	case *tg.MessageEntityCashtag:
		return "cashtag"
	case *tg.MessageEntityUnderline:
		return "underline"
	case *tg.MessageEntityStrike:
		return "strikethrough"
	case *tg.MessageEntityBlockquote:
		return "blockquote"
	case *tg.MessageEntityBankCard:
		return "bank_card"
	case *tg.MessageEntitySpoiler:
		return "spoiler"
	case *tg.MessageEntityCustomEmoji:
		return "custom_emoji"
	default:
		return "unknown"
	}
}

// convert turns one raw history item into an official Message.
func (e *exporter) convert(ctx context.Context, m tg.MessageClass) (ExportMessage, error) {
	switch msg := m.(type) {
	case *tg.Message:
		return e.convertMessage(ctx, msg)
	case *tg.MessageService:
		return e.convertService(msg), nil
	default:
		return ExportMessage{}, fmt.Errorf("unsupported message type %T", m)
	}
}

// convertMessage converts a regular message.
func (e *exporter) convertMessage(ctx context.Context, msg *tg.Message) (ExportMessage, error) {
	from, fromID := e.senderName(msg)
	text, textEntities := splitTextEntities(msg.Message, msg.Entities)
	em := ExportMessage{
		ID:           msg.ID,
		Type:         "message",
		Date:         isoDate(int64(msg.Date)),
		DateUnixtime: strconv.FormatInt(int64(msg.Date), 10),
		From:         from,
		FromID:       fromID,
		Text:         text,
		TextEntities: textEntities,
	}
	if msg.EditDate > 0 {
		em.Edited = isoDate(int64(msg.EditDate))
		em.EditedUnixtime = strconv.FormatInt(int64(msg.EditDate), 10)
	}
	if replyTo, ok := msg.GetReplyTo(); ok {
		if h, ok := replyTo.(*tg.MessageReplyHeader); ok {
			em.ReplyToMessageID = h.ReplyToMsgID
		}
	}
	if fwd, ok := msg.GetFwdFrom(); ok {
		em.ForwardedFrom = e.forwardName(fwd)
		if fwd.SavedFromPeer != nil {
			em.SavedFrom = e.peerName(fwd.SavedFromPeer)
		}
	}
	if viaBot, ok := msg.GetViaBotID(); ok {
		if u, ok := e.users[viaBot]; ok && u.Username != "" {
			em.ViaBot = u.Username
		}
	}
	if msg.PostAuthor != "" {
		em.Author = msg.PostAuthor
	}
	if msg.TTLPeriod > 0 {
		em.SelfDestructPeriodSeconds = msg.TTLPeriod
	}
	em.Buttons = parseButtons(msg.ReplyMarkup)
	if err := e.convertMedia(ctx, msg, &em); err != nil {
		return ExportMessage{}, err
	}
	return em, nil
}

// forwardName resolves the forwarded-from display name.
func (e *exporter) forwardName(fwd tg.MessageFwdHeader) string {
	if fwd.FromName != "" {
		return fwd.FromName
	}
	if fwd.FromID != nil {
		return e.peerName(fwd.FromID)
	}
	return ""
}

// peerName resolves any peer to a display name.
func (e *exporter) peerName(peer tg.PeerClass) string {
	id := peerIDNum(peer)
	switch peer.(type) {
	case *tg.PeerUser:
		if u, ok := e.users[id]; ok {
			return displayName(u)
		}
	case *tg.PeerChannel:
		if ch, ok := e.chats[id]; ok {
			if c, ok := ch.(*tg.Channel); ok {
				return c.Title
			}
		}
	case *tg.PeerChat:
		if ch, ok := e.chats[id]; ok {
			if c, ok := ch.(*tg.Chat); ok {
				return c.Title
			}
		}
	}
	return ""
}

// convertService converts a service message.
func (e *exporter) convertService(msg *tg.MessageService) ExportMessage {
	from, fromID := "", ""
	if msg.FromID != nil {
		from = e.peerName(msg.FromID)
		fromID = fromIDString(msg.FromID)
	} else {
		from, fromID = e.inferSender(msg.Out)
	}
	em := ExportMessage{
		ID:           msg.ID,
		Type:         "service",
		Action:       serviceActionName(msg.Action),
		Date:         isoDate(int64(msg.Date)),
		DateUnixtime: strconv.FormatInt(int64(msg.Date), 10),
		From:         from,
		FromID:       fromID,
		Text:         "",
		TextEntities: []ExportEntity{},
		Actor:        from,
		ActorID:      fromID,
	}
	e.fillServiceDetails(msg, &em)
	return em
}

// fillServiceDetails fills action-specific fields of a service message.
func (e *exporter) fillServiceDetails(msg *tg.MessageService, em *ExportMessage) {
	userNames := func(ids []int64) []string {
		out := []string{}
		for _, id := range ids {
			if u, ok := e.users[id]; ok {
				out = append(out, displayName(u))
			}
		}
		return out
	}
	userName := func(id int64) string {
		if u, ok := e.users[id]; ok {
			return displayName(u)
		}
		return ""
	}
	switch a := msg.Action.(type) {
	case *tg.MessageActionChatCreate:
		em.Title = a.Title
	case *tg.MessageActionChatEditTitle:
		em.Title = a.Title
	case *tg.MessageActionChatAddUser:
		em.Members = userNames(a.Users)
	case *tg.MessageActionChatDeleteUser:
		if n := userName(a.UserID); n != "" {
			em.Members = []string{n}
		}
	case *tg.MessageActionChatJoinedByLink:
		em.Inviter = userName(a.InviterID)
	case *tg.MessageActionGameScore:
		em.Score = a.Score
	case *tg.MessageActionPaymentSent:
		em.Amount = a.TotalAmount
		em.Currency = a.Currency
		em.Recurring = recurringName(a)
	case *tg.MessageActionPhoneCall:
		if a.Duration > 0 {
			em.DurationSeconds = a.Duration
		}
		em.DiscardReason = discardReasonName(a)
	case *tg.MessageActionSetMessagesTTL:
		em.Period = a.Period
	case *tg.MessageActionGroupCallScheduled:
		em.ScheduleDate = a.ScheduleDate
	case *tg.MessageActionGiftPremium:
		em.Currency = a.Currency
		em.Amount = a.Amount
		if a.Days > 0 {
			em.Months = a.Days / 30
		}
	case *tg.MessageActionTopicCreate:
		em.Title = a.Title
	case *tg.MessageActionTopicEdit:
		em.NewTitle = a.Title
		em.NewIconEmojiID = strconv.FormatInt(a.IconEmojiID, 10)
	case *tg.MessageActionRequestedPeer:
		em.ButtonID = a.ButtonID
		if len(a.Peers) > 0 {
			em.PeerID = peerIDNum(a.Peers[0])
		}
	case *tg.MessageActionGiftCode:
		if a.Days > 0 {
			em.Months = a.Days / 30
		}
	case *tg.MessageActionGeoProximityReached:
		em.ToID = peerIDNum(a.ToID)
		em.To = e.peerName(a.ToID)
		em.Distance = a.Distance
	}
}

// recurringName renders a payment's recurring flag.
func recurringName(a *tg.MessageActionPaymentSent) string {
	if a.RecurringInit {
		return "init"
	}
	if a.RecurringUsed {
		return "used"
	}
	return ""
}

// discardReasonName renders a call's discard reason.
func discardReasonName(a *tg.MessageActionPhoneCall) string {
	if a.Reason == nil {
		return ""
	}
	switch a.Reason.(type) {
	case *tg.PhoneCallDiscardReasonBusy:
		return "busy"
	case *tg.PhoneCallDiscardReasonDisconnect:
		return "disconnect"
	case *tg.PhoneCallDiscardReasonHangup:
		return "hangup"
	case *tg.PhoneCallDiscardReasonMissed:
		return "missed"
	default:
		return ""
	}
}

// serviceActionName maps a service-message action to the official
// `action` string. Unmapped actions return "".
func serviceActionName(a tg.MessageActionClass) string {
	switch v := a.(type) {
	case *tg.MessageActionChatCreate:
		return "create_group"
	case *tg.MessageActionChatEditTitle:
		return "edit_group_title"
	case *tg.MessageActionChatEditPhoto:
		return "edit_group_photo"
	case *tg.MessageActionChatDeletePhoto:
		return "delete_group_photo"
	case *tg.MessageActionChatAddUser:
		return "invite_members"
	case *tg.MessageActionChatDeleteUser:
		return "remove_members"
	case *tg.MessageActionChatJoinedByLink:
		return "join_group_by_link"
	case *tg.MessageActionChannelCreate:
		return "create_channel"
	case *tg.MessageActionChatMigrateTo:
		return "migrate_to_supergroup"
	case *tg.MessageActionChannelMigrateFrom:
		return "migrate_from_group"
	case *tg.MessageActionPinMessage:
		return "pin_message"
	case *tg.MessageActionHistoryClear:
		return "clear_history"
	case *tg.MessageActionGameScore:
		return "score_in_game"
	case *tg.MessageActionPaymentSent:
		return "send_payment"
	case *tg.MessageActionPhoneCall:
		return "phone_call"
	case *tg.MessageActionScreenshotTaken:
		return "take_screenshot"
	case *tg.MessageActionCustomAction:
		return "custom_action"
	case *tg.MessageActionBotAllowed:
		return "allow_sending_messages"
	case *tg.MessageActionSecureValuesSentMe:
		return "send_passport_values"
	case *tg.MessageActionContactSignUp:
		return "joined_telegram"
	case *tg.MessageActionGroupCall:
		return "group_call"
	case *tg.MessageActionInviteToGroupCall:
		return "invite_to_group_call"
	case *tg.MessageActionSetMessagesTTL:
		return "set_messages_ttl"
	case *tg.MessageActionGroupCallScheduled:
		return "group_call_scheduled"
	case *tg.MessageActionSetChatTheme:
		return "edit_chat_theme"
	case *tg.MessageActionChatJoinedByRequest:
		return "join_group_by_request"
	case *tg.MessageActionWebViewDataSentMe:
		return "send_webview_data"
	case *tg.MessageActionWebViewDataSent:
		return "send_webview_data"
	case *tg.MessageActionGiftPremium:
		return "send_premium_gift"
	case *tg.MessageActionTopicCreate:
		return "topic_created"
	case *tg.MessageActionTopicEdit:
		return "topic_edit"
	case *tg.MessageActionSuggestProfilePhoto:
		return "suggest_profile_photo"
	case *tg.MessageActionRequestedPeer:
		return "requested_peer"
	case *tg.MessageActionGiveawayLaunch:
		return "giveaway_launch"
	case *tg.MessageActionGiftCode:
		return "gift_code_prize"
	case *tg.MessageActionSetChatWallPaper:
		if v.Same {
			return "set_same_chat_wallpaper"
		}
		return "set_chat_wallpaper"
	case *tg.MessageActionGeoProximityReached:
		return "proximity_reached"
	default:
		return ""
	}
}
