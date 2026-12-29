package botconn

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dalroot/gramagent/internal/events"
)

// Start launches the bot runtime when a bot is connected. It is a
// no-op (not an error) before setup, and safe to call again after
// setup connects a bot.
func (s *Service) Start(ctx context.Context) {
	set := s.settings.Get()
	if !set.Connected {
		return
	}
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.running = true
	s.mu.Unlock()
	go func() {
		_ = s.Run(runCtx)
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()
}

// Stop halts the bot runtime.
func (s *Service) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}

// Run long-polls bot updates until ctx is done. The bot is the
// agent's full control panel: the owner's chat and media become
// events for the agent, commands and glass buttons drive the panel
// (status, tasks, approvals, settings), and everyone else is ignored
// entirely — no reply, no event. Before pairing, only the one-time
// pairing code is accepted, from a private chat.
func (s *Service) Run(ctx context.Context) error {
	bot, _, err := s.botClient()
	if err != nil {
		return err
	}
	_ = bot.SetMyCommands(ctx, botCommands())
	var offset int64
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		updates, err := bot.GetUpdates(ctx, offset, 25*time.Second)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(2 * time.Second):
			}
			continue
		}
		for _, u := range updates {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			s.handleUpdate(ctx, bot, s.settings.Get(), u)
		}
	}
}

// handleUpdate applies pairing and the owner-only rule to one update.
func (s *Service) handleUpdate(ctx context.Context, bot *BotAPI, set Settings, u Update) {
	if u.CallbackQuery != nil {
		s.handleCallback(ctx, bot, set, u.CallbackQuery)
		return
	}
	msg := u.Message
	if msg == nil || msg.From == nil {
		return
	}
	if !set.Paired {
		s.handlePairing(ctx, bot, set, msg)
		return
	}
	if msg.From.ID != set.OwnerChatID || msg.Chat.ID != set.OwnerChatID {
		return // not the owner: no command, no event, no reply
	}
	if cmd, ok := parseCommand(msg.Text); ok {
		s.handleCommand(ctx, bot, set, msg, cmd)
		return
	}
	kind, file := msg.Media()
	ev := BotEvent{
		Type:      "message",
		Time:      time.Unix(msg.Date, 0).UTC(),
		ChatID:    msg.Chat.ID,
		FromID:    msg.From.ID,
		MessageID: msg.MessageID,
		Text:      msg.Text,
		Caption:   msg.Caption,
	}
	if kind != "" && file != nil {
		ev.Type = "media"
		ev.MediaKind = kind
		if path, err := s.downloadMedia(ctx, bot, kind, file); err == nil {
			ev.MediaPath = path
		}
	}
	s.panel.AppendEvent(ev)
	if s.sink != nil {
		_ = s.sink.Append(events.Event{
			ID:        fmt.Sprintf("bot:%d", msg.MessageID),
			Type:      "bot_message",
			Time:      ev.Time,
			ChatID:    msg.Chat.ID,
			FromID:    msg.From.ID,
			FromName:  msg.From.FirstName,
			MessageID: msg.MessageID,
			Text:      msg.Text,
			Caption:   msg.Caption,
			Media:     kind,
			MediaPath: ev.MediaPath,
		})
	}
}

// parseCommand extracts a panel command (/start, /status, …).
func parseCommand(text string) (string, bool) {
	t := strings.TrimSpace(text)
	if !strings.HasPrefix(t, "/") {
		return "", false
	}
	name := strings.Fields(t)[0]
	name = strings.TrimPrefix(name, "/")
	if i := strings.Index(name, "@"); i >= 0 {
		name = name[:i]
	}
	switch name {
	case "start", "status", "tasks", "approvals", "settings", "help":
		return name, true
	}
	return "", false
}

func (s *Service) handleCommand(ctx context.Context, bot *BotAPI, set Settings, msg *BotMessage, cmd string) {
	view := cmd
	if cmd == "start" {
		view = "main"
	}
	text, buttons := s.menuView(view)
	msgID, err := bot.SendMessage(ctx, set.OwnerChatID, text, buttons)
	if err == nil && view == "tasks" {
		s.panel.SetTasksMessageID(msgID)
	}
	s.panel.AppendEvent(BotEvent{
		Type: "command", ChatID: msg.Chat.ID, FromID: msg.From.ID,
		MessageID: msg.MessageID, Text: msg.Text, Action: cmd,
	})
}

// handlePairing binds the owner when a private chat sends the
// one-time pairing code. Wrong codes get no reply at all.
func (s *Service) handlePairing(ctx context.Context, bot *BotAPI, set Settings, msg *BotMessage) {
	if msg.Chat.Type != "private" || set.PairingCodeHash == "" {
		return
	}
	if !set.PairingExpires.IsZero() && time.Now().After(set.PairingExpires) {
		return
	}
	code := strings.TrimSpace(msg.Text)
	code = strings.TrimSpace(strings.TrimPrefix(code, "/pair"))
	code = strings.TrimSpace(strings.TrimPrefix(code, "/start"))
	if pairingHash(code) != set.PairingCodeHash {
		return
	}
	set.OwnerChatID = msg.From.ID
	set.Paired = true
	set.PairingCodeHash = ""
	set.PairingExpires = time.Time{}
	if err := s.settings.Save(set); err != nil {
		return
	}
	s.mu.Lock()
	s.pairingCode = ""
	s.mu.Unlock()
	s.panel.AppendEvent(BotEvent{
		Type: "paired", ChatID: msg.Chat.ID, FromID: msg.From.ID, MessageID: msg.MessageID,
	})
	text, buttons := s.mainMenu()
	_, _ = bot.SendMessage(ctx, set.OwnerChatID,
		s.tr("✅ جفت شدی؛ از حالا فقط تو مالک این پنلی.\n\n", "✅ Paired; you are now this panel's only owner.\n\n")+text, buttons)
}

// downloadMedia saves an owner media file into the data directory.
func (s *Service) downloadMedia(ctx context.Context, bot *BotAPI, kind string, file *BotFile) (string, error) {
	remotePath, err := bot.GetFile(ctx, file.FileID)
	if err != nil {
		return "", err
	}
	data, err := bot.DownloadFile(ctx, remotePath)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	dir := s.mediaDir
	s.mu.Unlock()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := filepath.Base(file.FileName)
	if name == "" || name == "." {
		ext := filepath.Ext(remotePath)
		if ext == "" {
			ext = mediaExt(kind)
		}
		name = fmt.Sprintf("%s-%s%s", kind, file.FileID, ext)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func mediaExt(kind string) string {
	switch kind {
	case "photo":
		return ".jpg"
	case "video", "animation":
		return ".mp4"
	case "voice":
		return ".ogg"
	case "audio":
		return ".mp3"
	case "sticker":
		return ".webp"
	default:
		return ".bin"
	}
}

// handleCallback routes glass-button clicks: approval decisions,
// panel navigation, task control, settings and notification acks.
// Every owner click becomes an event for the agent; menus edit in
// place. Non-owners get no event and no panel.
func (s *Service) handleCallback(ctx context.Context, bot *BotAPI, set Settings, cb *CallbackQuery) {
	if !set.Paired || cb.From.ID != set.OwnerChatID {
		_ = bot.AnswerCallback(ctx, cb.ID, s.tr("فقط مالک می‌تواند استفاده کند", "Only the owner can use this"))
		return
	}
	parts := strings.Split(cb.Data, ":")
	verb := parts[0]
	chatID := set.OwnerChatID
	msgID := 0
	if cb.Message != nil {
		chatID = cb.Message.Chat.ID
		msgID = cb.Message.MessageID
	}
	edit := func(view string) {
		text, buttons := s.menuView(view)
		if msgID > 0 {
			_ = bot.EditMessageTextButtons(ctx, chatID, msgID, text, buttons)
		} else {
			_, _ = bot.SendMessage(ctx, chatID, text, buttons)
		}
		if view == "tasks" && msgID > 0 {
			s.panel.SetTasksMessageID(msgID)
		}
	}
	switch verb {
	case "approve", "deny":
		if len(parts) < 2 {
			return
		}
		req, decided := s.approvals.HandleCallback(parts[1], cb.From.ID, verb == "approve")
		if !decided {
			_ = bot.AnswerCallback(ctx, cb.ID, s.tr("این درخواست دیگر فعال نیست", "This request is no longer active"))
			return
		}
		answer := "✅ تأیید شد"
		if verb == "deny" {
			answer = "❌ رد شد"
		}
		_ = bot.AnswerCallback(ctx, cb.ID, answer)
		if cb.Message != nil && strings.Contains(cb.Message.Text, "\n•") {
			edit("approvals")
		} else if msgID > 0 {
			_ = bot.EditMessageText(ctx, chatID, msgID, req.DecidedText())
		}
		s.panel.AppendEvent(BotEvent{
			Type: "approval", ChatID: chatID, FromID: cb.From.ID, MessageID: msgID,
			CallbackData: cb.Data, Action: verb, Text: req.Title,
		})
	case "menu":
		view := "main"
		if len(parts) > 1 {
			view = parts[1]
		}
		_ = bot.AnswerCallback(ctx, cb.ID, "")
		edit(view)
		s.panel.AppendEvent(BotEvent{
			Type: "callback", ChatID: chatID, FromID: cb.From.ID, MessageID: msgID,
			CallbackData: cb.Data, Action: view,
		})
	case "task":
		if len(parts) < 3 {
			return
		}
		action, taskID := parts[1], parts[2]
		status := map[string]string{"pause": "paused", "resume": "running", "cancel": "cancelled"}[action]
		if status == "" {
			return
		}
		task, err := s.panel.UpdateTask(taskID, status, "")
		if err != nil {
			_ = bot.AnswerCallback(ctx, cb.ID, s.tr("کار پیدا نشد", "Task not found"))
			return
		}
		_ = bot.AnswerCallback(ctx, cb.ID, taskStatusIcon(status)+" "+task.Title)
		edit("tasks")
		s.panel.AppendEvent(BotEvent{
			Type: "task_action", ChatID: chatID, FromID: cb.From.ID, MessageID: msgID,
			CallbackData: cb.Data, TaskID: taskID, Action: action, Text: task.Title,
		})
	case "settings":
		if len(parts) < 2 {
			return
		}
		set2 := s.panel.Settings()
		switch parts[1] {
		case "notifications":
			set2.Notifications = !set2.Notifications
		case "timeout":
			switch set2.ApprovalTimeoutSec {
			case 60:
				set2.ApprovalTimeoutSec = 300
			case 300:
				set2.ApprovalTimeoutSec = 900
			default:
				set2.ApprovalTimeoutSec = 60
			}
		case "language":
			if set2.Language == "fa" {
				set2.Language = "en"
			} else {
				set2.Language = "fa"
			}
		default:
			return
		}
		_, _ = s.panel.UpdateSettings(set2)
		_ = bot.AnswerCallback(ctx, cb.ID, s.tr("ذخیره شد", "Saved"))
		edit("settings")
		s.panel.AppendEvent(BotEvent{
			Type: "callback", ChatID: chatID, FromID: cb.From.ID, MessageID: msgID,
			CallbackData: cb.Data, Action: "settings:" + parts[1],
		})
	case "notify":
		_ = bot.AnswerCallback(ctx, cb.ID, s.tr("ثبت شد", "Noted"))
		if msgID > 0 && cb.Message != nil {
			_ = bot.EditMessageText(ctx, chatID, msgID, cb.Message.Text+"\n\n✔️")
		}
		action := "ack"
		if len(parts) > 2 {
			action = parts[2]
		}
		s.panel.AppendEvent(BotEvent{
			Type: "callback", ChatID: chatID, FromID: cb.From.ID, MessageID: msgID,
			CallbackData: cb.Data, Action: "notify:" + action,
		})
	}
}

// OwnerChatIDString renders the owner chat for display.
func OwnerChatIDString(id int64) string {
	return strconv.FormatInt(id, 10)
}
