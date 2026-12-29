package botconn

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// DefaultBotAPIBase is Telegram's Bot API endpoint. Tests point the
// client at a fake server instead; no test talks to Telegram.
const DefaultBotAPIBase = "https://api.telegram.org"

// BotUser is the bot identity returned by getMe.
type BotUser struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	Username  string `json:"username"`
}

// InlineButton is one glass button.
type InlineButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data"`
}

// Update is one Bot API update (message or callback_query).
type Update struct {
	UpdateID      int64          `json:"update_id"`
	Message       *BotMessage    `json:"message,omitempty"`
	CallbackQuery *CallbackQuery `json:"callback_query,omitempty"`
}

// BotFile is a media attachment in a bot message.
type BotFile struct {
	FileID   string `json:"file_id"`
	FileName string `json:"file_name,omitempty"`
	MimeType string `json:"mime_type,omitempty"`
	FileSize int64  `json:"file_size,omitempty"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
}

// BotMessage is a message received by the bot.
type BotMessage struct {
	MessageID      int         `json:"message_id"`
	From           *BotUser    `json:"from,omitempty"`
	Chat           BotChat     `json:"chat"`
	Date           int64       `json:"date"`
	Text           string      `json:"text,omitempty"`
	Caption        string      `json:"caption,omitempty"`
	Photo          []BotFile   `json:"photo,omitempty"`
	Video          *BotFile    `json:"video,omitempty"`
	Animation      *BotFile    `json:"animation,omitempty"`
	Voice          *BotFile    `json:"voice,omitempty"`
	Audio          *BotFile    `json:"audio,omitempty"`
	Document       *BotFile    `json:"document,omitempty"`
	Sticker        *BotFile    `json:"sticker,omitempty"`
	ReplyToMessage *BotMessage `json:"reply_to_message,omitempty"`
}

// Media returns the attachment kind and file, or ("", nil) for text.
func (m *BotMessage) Media() (string, *BotFile) {
	switch {
	case len(m.Photo) > 0:
		return "photo", &m.Photo[len(m.Photo)-1]
	case m.Video != nil:
		return "video", m.Video
	case m.Animation != nil:
		return "animation", m.Animation
	case m.Voice != nil:
		return "voice", m.Voice
	case m.Audio != nil:
		return "audio", m.Audio
	case m.Sticker != nil:
		return "sticker", m.Sticker
	case m.Document != nil:
		return "document", m.Document
	}
	return "", nil
}

// BotCommand is one entry of the bot command menu.
type BotCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// BotChat identifies a chat in a bot update.
type BotChat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

// CallbackQuery is a glass-button click.
type CallbackQuery struct {
	ID      string      `json:"id"`
	From    BotUser     `json:"from"`
	Message *BotMessage `json:"message,omitempty"`
	Data    string      `json:"data,omitempty"`
}

// BotAPI is a minimal Bot API client. The token is held in memory
// only and never appears in errors or logs.
type BotAPI struct {
	base  string
	token string
	http  *http.Client
}

// NewBotAPI builds a client. An empty base uses DefaultBotAPIBase.
func NewBotAPI(base, token string) *BotAPI {
	if base == "" {
		base = DefaultBotAPIBase
	}
	return &BotAPI{base: base, token: token, http: &http.Client{}}
}

type apiResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	Description string          `json:"description"`
}

func (b *BotAPI) call(ctx context.Context, method string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	url := b.base + "/bot" + b.token + "/" + method
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("bot api %s: %w", method, err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.http.Do(req)
	if err != nil {
		// The URL carries the token; never wrap the raw error.
		return fmt.Errorf("bot api %s: request failed", method)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("bot api %s: read response failed", method)
	}
	var ar apiResponse
	if err := json.Unmarshal(data, &ar); err != nil {
		return fmt.Errorf("bot api %s: bad response (http %d)", method, resp.StatusCode)
	}
	if !ar.OK {
		return fmt.Errorf("bot api %s: %s", method, ar.Description)
	}
	if out != nil {
		if err := json.Unmarshal(ar.Result, out); err != nil {
			return fmt.Errorf("bot api %s: bad result: %w", method, err)
		}
	}
	return nil
}

// GetMe verifies the token and returns the bot identity.
func (b *BotAPI) GetMe(ctx context.Context) (BotUser, error) {
	var me BotUser
	err := b.call(ctx, "getMe", map[string]any{}, &me)
	return me, err
}

// SendMessage sends text to a chat, optionally with glass buttons,
// and returns the message ID.
func (b *BotAPI) SendMessage(ctx context.Context, chatID int64, text string, buttons [][]InlineButton) (int, error) {
	return b.SendMessageReply(ctx, chatID, text, 0, buttons)
}

// SendMessageReply sends text, optionally as a reply to replyTo.
func (b *BotAPI) SendMessageReply(ctx context.Context, chatID int64, text string, replyTo int, buttons [][]InlineButton) (int, error) {
	payload := map[string]any{"chat_id": chatID, "text": text}
	if replyTo > 0 {
		payload["reply_parameters"] = map[string]any{"message_id": replyTo}
	}
	if len(buttons) > 0 {
		payload["reply_markup"] = map[string]any{"inline_keyboard": buttons}
	}
	var msg BotMessage
	if err := b.call(ctx, "sendMessage", payload, &msg); err != nil {
		return 0, err
	}
	return msg.MessageID, nil
}

// EditMessageText replaces a message's text and removes its buttons:
// the in-place edit after an approval click.
func (b *BotAPI) EditMessageText(ctx context.Context, chatID int64, messageID int, text string) error {
	return b.call(ctx, "editMessageText", map[string]any{
		"chat_id":    chatID,
		"message_id": messageID,
		"text":       text,
	}, nil)
}

// AnswerCallback acknowledges a glass-button click so the client
// stops showing its progress spinner.
func (b *BotAPI) AnswerCallback(ctx context.Context, callbackID, text string) error {
	return b.call(ctx, "answerCallbackQuery", map[string]any{
		"callback_query_id": callbackID,
		"text":              text,
	}, nil)
}

// GetUpdates long-polls for updates. allowed_updates always includes
// message and callback_query, so glass-button clicks are delivered.
func (b *BotAPI) GetUpdates(ctx context.Context, offset int64, timeout time.Duration) ([]Update, error) {
	secs := int(timeout / time.Second)
	if secs < 0 {
		secs = 0
	}
	var updates []Update
	err := b.call(ctx, "getUpdates", map[string]any{
		"offset":          offset,
		"timeout":         secs,
		"allowed_updates": []string{"message", "callback_query"},
	}, &updates)
	return updates, err
}

// EditMessageTextButtons replaces a message's text and buttons in
// place (menu navigation, task status, decided cards with no buttons).
func (b *BotAPI) EditMessageTextButtons(ctx context.Context, chatID int64, messageID int, text string, buttons [][]InlineButton) error {
	payload := map[string]any{"chat_id": chatID, "message_id": messageID, "text": text}
	if buttons != nil {
		payload["reply_markup"] = map[string]any{"inline_keyboard": buttons}
	}
	return b.call(ctx, "editMessageText", payload, nil)
}

// SendChatAction shows "typing…" (or another action) in the chat.
func (b *BotAPI) SendChatAction(ctx context.Context, chatID int64, action string) error {
	if action == "" {
		action = "typing"
	}
	return b.call(ctx, "sendChatAction", map[string]any{"chat_id": chatID, "action": action}, nil)
}

// SetMyCommands registers the bot command menu.
func (b *BotAPI) SetMyCommands(ctx context.Context, commands []BotCommand) error {
	return b.call(ctx, "setMyCommands", map[string]any{"commands": commands}, nil)
}

// GetFile resolves a file_id to its download path.
func (b *BotAPI) GetFile(ctx context.Context, fileID string) (string, error) {
	var out struct {
		FilePath string `json:"file_path"`
	}
	if err := b.call(ctx, "getFile", map[string]any{"file_id": fileID}, &out); err != nil {
		return "", err
	}
	return out.FilePath, nil
}

// DownloadFile fetches a bot file by its getFile path. The token is
// in the URL, so errors never wrap the raw transport error.
func (b *BotAPI) DownloadFile(ctx context.Context, filePath string) ([]byte, error) {
	url := b.base + "/file/bot" + b.token + "/" + filePath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("bot api download: bad request")
	}
	resp, err := b.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("bot api download: request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("bot api download: http %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 50<<20))
}

// SendMedia uploads a local file as photo/video/voice/audio/document
// (or sticker) with an optional caption, returning the message ID.
func (b *BotAPI) SendMedia(ctx context.Context, chatID int64, kind, path, caption string) (int, error) {
	methods := map[string]string{
		"photo": "sendPhoto", "video": "sendVideo", "voice": "sendVoice",
		"audio": "sendAudio", "document": "sendDocument", "sticker": "sendSticker",
		"animation": "sendAnimation",
	}
	method, ok := methods[kind]
	if !ok {
		return 0, fmt.Errorf("unsupported media kind %q", kind)
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("open media file: %w", err)
	}
	defer f.Close()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("chat_id", fmt.Sprintf("%d", chatID))
	if caption != "" && kind != "sticker" {
		_ = mw.WriteField("caption", caption)
	}
	part, err := mw.CreateFormFile(kind, filepath.Base(path))
	if err != nil {
		return 0, err
	}
	if _, err := io.Copy(part, f); err != nil {
		return 0, err
	}
	if err := mw.Close(); err != nil {
		return 0, err
	}
	url := b.base + "/bot" + b.token + "/" + method
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, &body)
	if err != nil {
		return 0, fmt.Errorf("bot api %s: bad request", method)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := b.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("bot api %s: request failed", method)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return 0, fmt.Errorf("bot api %s: read response failed", method)
	}
	var ar apiResponse
	if err := json.Unmarshal(data, &ar); err != nil || !ar.OK {
		return 0, fmt.Errorf("bot api %s: %s", method, ar.Description)
	}
	var msg BotMessage
	if err := json.Unmarshal(ar.Result, &msg); err != nil {
		return 0, fmt.Errorf("bot api %s: bad result", method)
	}
	return msg.MessageID, nil
}
