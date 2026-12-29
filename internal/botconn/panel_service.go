package botconn

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dalroot/gramagent/internal/approvals"
)

// ConfigurePanel sets where owner media is saved and which local
// directories the agent may send media from. Defaults live beside the
// bot settings file.
func (s *Service) ConfigurePanel(mediaDir string, allowedDirs []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if mediaDir != "" {
		s.mediaDir = mediaDir
	}
	if len(allowedDirs) > 0 {
		s.allowedDirs = allowedDirs
	}
}

// PanelSettings returns the owner's bot preferences.
func (s *Service) PanelSettings() PanelSettings { return s.panel.Settings() }

// UpdatePanelSettings persists new bot preferences.
func (s *Service) UpdatePanelSettings(next PanelSettings) (PanelSettings, error) {
	return s.panel.UpdateSettings(next)
}

// WaitBotEvents long-polls the owner-event inbox (chat, media,
// callbacks, task actions) after the given cursor ID.
func (s *Service) WaitBotEvents(ctx context.Context, after int64, timeout time.Duration) []BotEvent {
	return s.panel.WaitEvents(ctx, after, timeout)
}

// Reply sends a chat reply to the owner, optionally threaded.
func (s *Service) Reply(ctx context.Context, text string, replyTo int) (int, error) {
	bot, set, err := s.botClient()
	if err != nil {
		return 0, err
	}
	if strings.TrimSpace(text) == "" {
		return 0, fmt.Errorf("text is required")
	}
	if set.OwnerChatID == 0 {
		return 0, fmt.Errorf("owner is not paired yet")
	}
	return bot.SendMessageReply(ctx, set.OwnerChatID, text, replyTo, nil)
}

// Typing shows the "typing…" action to the owner.
func (s *Service) Typing(ctx context.Context) error {
	bot, set, err := s.botClient()
	if err != nil {
		return err
	}
	if set.OwnerChatID == 0 {
		return fmt.Errorf("owner is not paired yet")
	}
	return bot.SendChatAction(ctx, set.OwnerChatID, "typing")
}

// EditBotMessage edits a message the agent sent through the bot.
func (s *Service) EditBotMessage(ctx context.Context, messageID int, text string) error {
	bot, set, err := s.botClient()
	if err != nil {
		return err
	}
	if messageID <= 0 || strings.TrimSpace(text) == "" {
		return fmt.Errorf("message_id and text are required")
	}
	return bot.EditMessageText(ctx, set.OwnerChatID, messageID, text)
}

// mediaKindForPath guesses the Bot API media kind from the extension.
func mediaKindForPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".webp":
		return "photo"
	case ".mp4", ".mov", ".mkv", ".webm":
		return "video"
	case ".gif":
		return "animation"
	case ".ogg", ".oga":
		return "voice"
	case ".mp3", ".m4a", ".wav", ".flac":
		return "audio"
	case ".webp-sticker":
		return "sticker"
	default:
		return "document"
	}
}

// SendMediaFile sends a local photo/video/voice/audio/file to the
// owner. The path must live under an allowed directory.
func (s *Service) SendMediaFile(ctx context.Context, path, caption, kind string) (int, error) {
	bot, set, err := s.botClient()
	if err != nil {
		return 0, err
	}
	if set.OwnerChatID == 0 {
		return 0, fmt.Errorf("owner is not paired yet")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return 0, err
	}
	s.mu.Lock()
	allowed := append([]string(nil), s.allowedDirs...)
	s.mu.Unlock()
	if len(allowed) > 0 {
		ok := false
		for _, dir := range allowed {
			d, err := filepath.Abs(dir)
			if err == nil && (abs == d || strings.HasPrefix(abs, d+string(filepath.Separator))) {
				ok = true
				break
			}
		}
		if !ok {
			return 0, fmt.Errorf("media path %s is outside the allowed directories", abs)
		}
	}
	if _, err := os.Stat(abs); err != nil {
		return 0, fmt.Errorf("media file: %w", err)
	}
	if kind == "" {
		kind = mediaKindForPath(abs)
	}
	return bot.SendMedia(ctx, set.OwnerChatID, kind, abs, caption)
}

// NotifyButton is one optional glass button on a notification; the
// owner's click arrives as a callback event with this action.
type NotifyButton struct {
	Text   string `json:"text"`
	Action string `json:"action"`
}

// Notify sends a result/news message to the owner. When the owner
// turned notifications off it is suppressed unless urgent; the
// returned bool says whether it was actually sent.
func (s *Service) Notify(ctx context.Context, text string, urgent bool, buttons []NotifyButton) (int, bool, error) {
	if strings.TrimSpace(text) == "" {
		return 0, false, fmt.Errorf("text is required")
	}
	if !urgent && !s.panel.Settings().Notifications {
		return 0, false, nil
	}
	bot, set, err := s.botClient()
	if err != nil {
		return 0, false, err
	}
	if set.OwnerChatID == 0 {
		return 0, false, fmt.Errorf("owner is not paired yet")
	}
	raw := make([]byte, 6)
	if _, err := rand.Read(raw); err != nil {
		return 0, false, err
	}
	notifyID := hex.EncodeToString(raw)
	var rows [][]InlineButton
	for _, b := range buttons {
		action := strings.TrimSpace(b.Action)
		if action == "" {
			action = "ack"
		}
		label := strings.TrimSpace(b.Text)
		if label == "" {
			label = s.tr("دیدم", "Got it")
		}
		rows = append(rows, []InlineButton{{Text: label, CallbackData: "notify:" + notifyID + ":" + action}})
	}
	msgID, err := bot.SendMessage(ctx, set.OwnerChatID, text, rows)
	return msgID, err == nil, err
}

// CreateTask registers an agent task in the owner's panel.
func (s *Service) CreateTask(ctx context.Context, title, status, detail string) (Task, error) {
	task, err := s.panel.CreateTask(title, status, detail)
	if err != nil {
		return Task{}, err
	}
	s.refreshTasksMessage(ctx)
	return task, nil
}

// Tasks lists the agent's registered tasks.
func (s *Service) Tasks() []Task { return s.panel.Tasks() }

// UpdateTask changes a task's status and edits the panel message.
func (s *Service) UpdateTask(ctx context.Context, id, status, detail string) (Task, error) {
	task, err := s.panel.UpdateTask(id, status, detail)
	if err != nil {
		return Task{}, err
	}
	s.refreshTasksMessage(ctx)
	return task, nil
}

// refreshTasksMessage edits the visible task-list message in place.
func (s *Service) refreshTasksMessage(ctx context.Context) {
	msgID := s.panel.TasksMessageID()
	if msgID <= 0 {
		return
	}
	bot, set, err := s.botClient()
	if err != nil || set.OwnerChatID == 0 {
		return
	}
	text, buttons := s.tasksMenu()
	_ = bot.EditMessageTextButtons(ctx, set.OwnerChatID, msgID, text, buttons)
}

// PendingApprovals lists approval cards waiting for the owner.
func (s *Service) PendingApprovals() []approvals.Request {
	return s.approvals.List(approvals.StatusPending)
}

// newPairingCode generates a one-time pairing code and its hash. The
// code is shown to the user once at setup; only the hash is stored.
func newPairingCode() (code, hash string, err error) {
	raw := make([]byte, 6)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	code = strings.ToUpper(hex.EncodeToString(raw)) // 12 hex chars
	sum := sha256.Sum256([]byte(code))
	return code, hex.EncodeToString(sum[:]), nil
}

func pairingHash(code string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(code))))
	return hex.EncodeToString(sum[:])
}

// finishSetup stores a connected bot. With an explicit owner the bot
// is paired immediately; without one a one-time pairing code is
// generated (returned in Status, held in memory only) and the first
// private chat that sends it becomes the owner.
func (s *Service) finishSetup(bot *BotAPI, me BotUser, ownerChatID int64) (Status, error) {
	set := Settings{
		Username:    me.Username,
		BotID:       me.ID,
		OwnerChatID: ownerChatID,
		TokenFile:   s.tokenPath,
		Connected:   true,
		Paired:      ownerChatID != 0,
	}
	code := ""
	if ownerChatID == 0 {
		var err error
		code, set.PairingCodeHash, err = newPairingCode()
		if err != nil {
			return Status{}, err
		}
		set.PairingExpires = time.Now().Add(30 * time.Minute).UTC()
	}
	if err := s.settings.Save(set); err != nil {
		return Status{}, err
	}
	s.mu.Lock()
	s.bot = bot
	s.pairingCode = code
	s.mu.Unlock()
	// Register the command menu; best effort, setup already succeeded.
	_ = bot.SetMyCommands(context.Background(), botCommands())
	return s.Status(), nil
}
