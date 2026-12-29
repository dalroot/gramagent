package botconn

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/dalroot/gramagent/internal/approvals"
	"github.com/dalroot/gramagent/internal/client"
	"github.com/dalroot/gramagent/internal/events"
)

// Account is the AgentGram account surface the connector needs: the
// pre-bot approval card, its in-place edit, and the @BotFather chat.
// It is the real client in production and a fake in tests.
type Account interface {
	PeerInfo(ctx context.Context, target string) (client.PeerInfo, error)
	Send(ctx context.Context, peer, text string) (int, error)
	Edit(ctx context.Context, peer string, msgID int, text string) error
	History(ctx context.Context, peer string, limit, offsetID int) ([]client.Message, error)
}

// Service is the bot connector: setup with approval cards, approval
// requests over whichever channel exists, and the bot runtime.
type Service struct {
	settings  *SettingsStore
	approvals *approvals.Store
	account   Account
	sink      *events.Sink
	tokenPath string
	// botAPIBase overrides the Bot API endpoint in tests.
	botAPIBase string
	// pollInterval is how often the BotFather conversation is checked
	// for a reply. Tests shrink it.
	pollInterval time.Duration
	// setupApprovalTimeout is the connect card lifetime. Tests shrink it.
	setupApprovalTimeout time.Duration

	panel       *PanelStore
	mediaDir    string
	allowedDirs []string

	mu          sync.Mutex
	bot         *BotAPI
	cancel      context.CancelFunc
	running     bool
	pairingCode string // in memory only, shown once at setup
}

// NewService builds the connector. account may be nil only in tests
// that never touch the account channel.
func NewService(settings *SettingsStore, approvalStore *approvals.Store, account Account, sink *events.Sink, tokenPath string) *Service {
	dir := filepath.Dir(settings.Path())
	panel, err := NewPanelStore(filepath.Join(dir, "bot-panel.json"))
	if err != nil {
		// Panel state is local JSON; if it cannot be opened the
		// connector still serves approvals, with an in-temp panel.
		panel, _ = NewPanelStore(filepath.Join(filepath.Dir(tokenPath), "bot-panel.json"))
	}
	return &Service{
		settings:             settings,
		approvals:            approvalStore,
		account:              account,
		sink:                 sink,
		tokenPath:            tokenPath,
		pollInterval:         2 * time.Second,
		setupApprovalTimeout: approvals.DefaultTimeout,
		panel:                panel,
		mediaDir:             filepath.Join(dir, "bot-media"),
	}
}

// Status reports the connector state without any secret.
func (s *Service) Status() Status {
	set := s.settings.Get()
	s.mu.Lock()
	running := s.running
	code := s.pairingCode
	s.mu.Unlock()
	if set.Paired {
		code = ""
	}
	return Status{
		Connected:   set.Connected,
		Username:    set.Username,
		BotID:       set.BotID,
		OwnerChatID: set.OwnerChatID,
		Running:     running,
		Paired:      set.Paired,
		PairingCode: code,
	}
}

// botClient returns a Bot API client for the connected bot, loading
// the token from its secure file (or the environment).
func (s *Service) botClient() (*BotAPI, Settings, error) {
	set := s.settings.Get()
	if !set.Connected {
		return nil, set, fmt.Errorf("no bot connected yet: run bot-setup first")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.bot != nil {
		return s.bot, set, nil
	}
	token := TokenFromEnv()
	if token == "" && set.TokenFile != "" {
		var err error
		token, err = ReadTokenFile(set.TokenFile)
		if err != nil {
			return nil, set, err
		}
	}
	if token == "" {
		return nil, set, fmt.Errorf("bot token not found: put it in %s or GRAMAGENT_BOT_TOKEN", set.TokenFile)
	}
	s.bot = NewBotAPI(s.botAPIBase, token)
	return s.bot, set, nil
}

// RequestApproval creates an approval card and delivers it over the
// best available channel: glass buttons in the connected bot, or a
// reply card from the AgentGram account to approverChat before a bot
// exists. The caller waits for the decision with WaitApproval.
func (s *Service) RequestApproval(ctx context.Context, title, details, destination, approverChat string, timeout time.Duration) (approvals.Request, error) {
	if timeout <= 0 && s.panel != nil {
		timeout = time.Duration(s.panel.Settings().ApprovalTimeoutSec) * time.Second
	}
	set := s.settings.Get()
	if set.Connected && set.OwnerChatID != 0 {
		return s.requestBotApproval(ctx, set, title, details, destination, timeout)
	}
	return s.requestAccountApproval(ctx, title, details, destination, approverChat, timeout)
}

func (s *Service) requestBotApproval(ctx context.Context, set Settings, title, details, destination string, timeout time.Duration) (approvals.Request, error) {
	bot, _, err := s.botClient()
	if err != nil {
		return approvals.Request{}, err
	}
	return s.sendBotApprovalCard(ctx, bot, set.OwnerChatID, title, details, destination, timeout)
}

// sendBotApprovalCard sends one glass-button approval card from bot
// to the owner. It works before setup too (connecting an existing
// bot), where bot is not the stored runtime client yet.
func (s *Service) sendBotApprovalCard(ctx context.Context, bot *BotAPI, ownerChatID int64, title, details, destination string, timeout time.Duration) (approvals.Request, error) {
	req, err := s.approvals.Create(approvals.CreateParams{
		Title:       title,
		Details:     details,
		Chat:        fmt.Sprintf("%d", ownerChatID),
		ChatID:      ownerChatID,
		ApproverID:  ownerChatID,
		Channel:     "bot",
		Destination: destination,
		Timeout:     timeout,
	})
	if err != nil {
		return approvals.Request{}, err
	}
	buttons := [][]InlineButton{{
		{Text: "✅ تأیید می‌کنم", CallbackData: "approve:" + req.ID},
		{Text: "❌ رد می‌کنم", CallbackData: "deny:" + req.ID},
	}}
	msgID, err := bot.SendMessage(ctx, ownerChatID, req.Text, buttons)
	if err != nil {
		s.approvals.Fail(req.ID)
		return approvals.Request{}, err
	}
	return s.approvals.SetMessage(req.ID, msgID)
}

// askBotApproval sends a glass-button card from bot itself and waits
// for the owner's click, polling updates directly because the bot
// runtime is not connected yet. The card is edited in place after
// the decision (buttons removed, decision appended). Non-owner
// clicks are answered and ignored. Nothing is stored by this call.
func (s *Service) askBotApproval(ctx context.Context, bot *BotAPI, me BotUser, ownerChatID int64, title, details, destination string) error {
	// Drain stale updates first so only clicks on this card count
	// and a webhook/other poller conflict surfaces before sending.
	var offset int64
	for i := 0; i < 10; i++ {
		updates, err := bot.GetUpdates(ctx, offset, 0)
		if err != nil {
			return fmt.Errorf("read bot updates before approval card: %w", err)
		}
		if len(updates) == 0 {
			break
		}
		for _, u := range updates {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
		}
	}
	req, err := s.sendBotApprovalCard(ctx, bot, ownerChatID, title, details, destination, s.setupApprovalTimeout)
	if err != nil {
		if isBotNotStarted(err) {
			return fmt.Errorf("ربات هنوز توسط مالک استارت نشده است؛ اول https://t.me/%s را باز کن و Start بزن، بعد دوباره تلاش کن (هیچ اتصالی ذخیره نشد)", me.Username)
		}
		return err
	}
	for {
		current, err := s.approvals.Get(req.ID)
		if err != nil {
			return err
		}
		if current.Status == approvals.StatusExpired {
			_ = bot.EditMessageText(ctx, ownerChatID, req.MessageID, current.DecidedText())
			return fmt.Errorf("approval expired before the user decided: %s", title)
		}
		remaining := time.Until(current.ExpiresAt)
		if remaining <= 0 {
			continue
		}
		poll := remaining
		if poll > 25*time.Second {
			poll = 25 * time.Second
		}
		updates, err := bot.GetUpdates(ctx, offset, poll)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("read bot updates for approval card: %w", err)
		}
		if len(updates) == 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(s.pollInterval):
			}
			continue
		}
		for _, u := range updates {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			cb := u.CallbackQuery
			if cb == nil {
				continue
			}
			verb, id, ok := strings.Cut(cb.Data, ":")
			if !ok || id != req.ID || (verb != "approve" && verb != "deny") {
				continue
			}
			if cb.From.ID != ownerChatID {
				_ = bot.AnswerCallback(ctx, cb.ID, "فقط مالک می‌تواند تأیید کند")
				continue
			}
			decided, ok := s.approvals.HandleCallback(req.ID, cb.From.ID, verb == "approve")
			if !ok {
				_ = bot.AnswerCallback(ctx, cb.ID, "این درخواست دیگر فعال نیست")
				continue
			}
			answer := "✅ تأیید شد"
			if verb == "deny" {
				answer = "❌ رد شد"
			}
			_ = bot.AnswerCallback(ctx, cb.ID, answer)
			msgID := req.MessageID
			if cb.Message != nil && cb.Message.MessageID > 0 {
				msgID = cb.Message.MessageID
			}
			_ = bot.EditMessageText(ctx, ownerChatID, msgID, decided.DecidedText())
			switch decided.Status {
			case approvals.StatusApproved:
				return nil
			case approvals.StatusDenied:
				return fmt.Errorf("user denied: %s", title)
			default:
				return fmt.Errorf("approval expired before the user decided: %s", title)
			}
		}
	}
}

// isBotNotStarted reports whether a send failed because the owner
// has not started the bot (or blocked it), so Telegram has no chat
// to deliver the approval card to.
func isBotNotStarted(err error) bool {
	msg := strings.ToLower(err.Error())
	for _, marker := range []string{"chat not found", "bot was blocked", "user is deactivated", "peer_id_invalid", "bot can't initiate conversation"} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

func (s *Service) requestAccountApproval(ctx context.Context, title, details, destination, approverChat string, timeout time.Duration) (approvals.Request, error) {
	if s.account == nil {
		return approvals.Request{}, fmt.Errorf("no bot connected and no account channel available")
	}
	if strings.TrimSpace(approverChat) == "" {
		return approvals.Request{}, fmt.Errorf("approver chat is required before a bot is connected")
	}
	info, err := s.account.PeerInfo(ctx, approverChat)
	if err != nil {
		return approvals.Request{}, err
	}
	if !info.IsUser || info.UserID == 0 {
		return approvals.Request{}, fmt.Errorf("approver chat %q is not a single user", approverChat)
	}
	fullDetails := details
	if strings.TrimSpace(destination) != "" {
		fullDetails = "مقصد دقیق: " + strings.TrimSpace(destination) + "\n\n" + details
	}
	req, err := s.approvals.Create(approvals.CreateParams{
		Title:       title,
		Details:     fullDetails,
		Chat:        approverChat,
		ChatID:      info.ChatID,
		ApproverID:  info.UserID,
		Channel:     "account",
		Destination: destination,
		Timeout:     timeout,
	})
	if err != nil {
		return approvals.Request{}, err
	}
	msgID, err := s.account.Send(ctx, approverChat, req.Text)
	if err != nil {
		s.approvals.Fail(req.ID)
		return approvals.Request{}, err
	}
	return s.approvals.SetMessage(req.ID, msgID)
}

// WaitApproval long-polls for a decision.
func (s *Service) WaitApproval(ctx context.Context, id string, timeout time.Duration) (approvals.Request, error) {
	return s.approvals.Wait(ctx, id, timeout)
}

// GetApproval returns one approval request.
func (s *Service) GetApproval(id string) (approvals.Request, error) {
	return s.approvals.Get(id)
}

// askApproval sends a card and waits for the user's explicit decision.
// Setup steps never proceed without it.
func (s *Service) askApproval(ctx context.Context, title, details, destination, approverChat string) error {
	req, err := s.RequestApproval(ctx, title, details, destination, approverChat, approvals.DefaultTimeout)
	if err != nil {
		return err
	}
	decided, err := s.approvals.Wait(ctx, req.ID, approvals.DefaultTimeout)
	if err != nil {
		return err
	}
	switch decided.Status {
	case approvals.StatusApproved:
		return nil
	case approvals.StatusDenied:
		return fmt.Errorf("user denied: %s", title)
	default:
		return fmt.Errorf("approval expired before the user decided: %s", title)
	}
}

// SendToOwner sends a plain message to the owner through the bot.
func (s *Service) SendToOwner(ctx context.Context, text string) (int, error) {
	bot, set, err := s.botClient()
	if err != nil {
		return 0, err
	}
	if strings.TrimSpace(text) == "" {
		return 0, fmt.Errorf("text is required")
	}
	return bot.SendMessage(ctx, set.OwnerChatID, text, nil)
}

// HandleAccountMessage feeds one incoming account message into the
// approval flow: a «تأیید»/«رد» reply decides its card, and the card
// message is edited in place. It reports whether a card was decided.
func (s *Service) HandleAccountMessage(ctx context.Context, ev events.Event) bool {
	if ev.Out || ev.ReplyTo <= 0 {
		return false
	}
	req, decided := s.approvals.HandleReply(ev.ChatID, ev.ReplyTo, ev.FromID, ev.Text)
	if !decided {
		return false
	}
	if s.account != nil && req.MessageID > 0 {
		_ = s.account.Edit(ctx, req.Chat, req.MessageID, req.DecidedText())
	}
	return true
}

// ExpireDue expires overdue cards and edits their messages in place.
func (s *Service) ExpireDue(ctx context.Context) {
	for _, req := range s.approvals.ExpireDue() {
		if req.MessageID <= 0 {
			continue
		}
		if req.Channel == "bot" {
			if bot, set, err := s.botClient(); err == nil {
				_ = bot.EditMessageText(ctx, set.OwnerChatID, req.MessageID, req.DecidedText())
			}
		} else if s.account != nil {
			_ = s.account.Edit(ctx, req.Chat, req.MessageID, req.DecidedText())
		}
	}
}

// ConnectExisting connects a bot the user already has. The token is
// read from tokenFile (or GRAMAGENT_BOT_TOKEN), verified with getMe,
// and the approval card is sent from that same bot with glass
// buttons; settings and token are only stored after the owner's
// click. The token itself is never returned or logged.
func (s *Service) ConnectExisting(ctx context.Context, tokenFile string, ownerChatID int64, approverChat string) (Status, error) {
	token := TokenFromEnv()
	if token == "" {
		if tokenFile == "" {
			tokenFile = s.tokenPath
		}
		var err error
		token, err = ReadTokenFile(tokenFile)
		if err != nil {
			return Status{}, err
		}
	}
	bot := NewBotAPI(s.botAPIBase, token)
	me, err := bot.GetMe(ctx)
	if err != nil {
		return Status{}, fmt.Errorf("verify bot token with getMe: %w", err)
	}
	if ownerChatID == 0 && strings.TrimSpace(approverChat) != "" && s.account != nil {
		info, err := s.account.PeerInfo(ctx, approverChat)
		if err != nil {
			return Status{}, err
		}
		if !info.IsUser || info.UserID == 0 {
			return Status{}, fmt.Errorf("approver chat %q is not a single user", approverChat)
		}
		ownerChatID = info.UserID
	}
	if ownerChatID == 0 {
		return Status{}, fmt.Errorf("owner_chat_id (or approver chat) is required: the approval card is sent from the bot itself to the owner")
	}
	details := fmt.Sprintf("ربات موجود: @%s (id %d)\nمالک: %d\nتوکن فقط در فایل امن ذخیره می‌شود و هیچ‌جا چاپ نمی‌شود.", me.Username, me.ID, ownerChatID)
	if err := s.askBotApproval(ctx, bot, me, ownerChatID, "اتصال ربات موجود به ایجنت‌گرام", details, "@"+me.Username); err != nil {
		return Status{}, err
	}
	if err := SaveToken(s.tokenPath, token); err != nil {
		return Status{}, err
	}
	return s.finishSetup(bot, me, ownerChatID)
}

// ErrUsernameTaken reports that BotFather rejected the username.
var ErrUsernameTaken = errors.New("bot username is already taken")

// CreateBot creates a new bot through @BotFather. The agent proposes
// name/username, the user may replace them with their own suggestion
// before this is called, and creation starts only after the user's
// approval card. When the username is taken, suggest is called for a
// new username and a fresh approval card is required before retrying.
func (s *Service) CreateBot(ctx context.Context, name, username string, ownerChatID int64, approverChat string, suggest func(taken string) (string, error)) (Status, error) {
	if s.account == nil {
		return Status{}, fmt.Errorf("creating a bot needs the AgentGram account channel")
	}
	name = strings.TrimSpace(name)
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	if name == "" {
		return Status{}, fmt.Errorf("bot name is required")
	}
	if !ValidBotUsername(username) {
		return Status{}, fmt.Errorf("invalid bot username %q: 5-32 letters/digits/underscores, ending in bot", username)
	}
	for {
		ownerLine := fmt.Sprintf("مالک: %d", ownerChatID)
		if ownerChatID == 0 {
			ownerLine = "مالک با کد جفت‌سازی یک‌بارمصرف در ربات ثابت می‌شود"
		}
		details := fmt.Sprintf("اسم ربات: %s\nآیدی ربات: @%s\n%s\nساخت از طریق @BotFather انجام می‌شود و توکن فقط در فایل امن ذخیره می‌شود.", name, username, ownerLine)
		if err := s.askApproval(ctx, "ساخت ربات جدید برای ایجنت‌گرام", details, "@"+username, approverChat); err != nil {
			return Status{}, err
		}
		token, err := s.createViaBotFather(ctx, name, username)
		if errors.Is(err, ErrUsernameTaken) {
			if suggest == nil {
				return Status{}, fmt.Errorf("%w: @%s — suggest another username and approve again", ErrUsernameTaken, username)
			}
			next, serr := suggest(username)
			if serr != nil {
				return Status{}, serr
			}
			next = strings.TrimPrefix(strings.TrimSpace(next), "@")
			if !ValidBotUsername(next) {
				return Status{}, fmt.Errorf("invalid bot username %q: 5-32 letters/digits/underscores, ending in bot", next)
			}
			username = next
			continue
		}
		if err != nil {
			return Status{}, err
		}
		bot := NewBotAPI(s.botAPIBase, token)
		me, err := bot.GetMe(ctx)
		if err != nil {
			return Status{}, fmt.Errorf("verify new bot with getMe: %w", err)
		}
		if err := SaveToken(s.tokenPath, token); err != nil {
			return Status{}, err
		}
		return s.finishSetup(bot, me, ownerChatID)
	}
}

// createViaBotFather runs the /newbot conversation and returns the
// token from BotFather's reply. The token is never logged.
func (s *Service) createViaBotFather(ctx context.Context, name, username string) (string, error) {
	const father = "@BotFather"
	seen := map[int]bool{}
	if msgs, err := s.account.History(ctx, father, 20, 0); err == nil {
		for _, m := range msgs {
			seen[m.ID] = true
		}
	}
	step := func(text string) (string, error) {
		if _, err := s.account.Send(ctx, father, text); err != nil {
			return "", fmt.Errorf("send to @BotFather: %w", err)
		}
		return s.waitBotFatherReply(ctx, father, seen)
	}
	if _, err := step("/newbot"); err != nil {
		return "", err
	}
	if _, err := step(name); err != nil {
		return "", err
	}
	reply, err := step(username)
	if err != nil {
		return "", err
	}
	if tok := ParseToken(reply); tok != "" {
		return tok, nil
	}
	lower := strings.ToLower(reply)
	switch {
	case strings.Contains(lower, "already taken"), strings.Contains(lower, "is taken"):
		return "", ErrUsernameTaken
	case strings.Contains(lower, "invalid"), strings.Contains(lower, "sorry"):
		return "", fmt.Errorf("BotFather rejected the username @%s: %s", username, strings.TrimSpace(reply))
	default:
		return "", fmt.Errorf("BotFather reply carried no token: %s", strings.TrimSpace(reply))
	}
}

// waitBotFatherReply polls the BotFather chat for the next incoming
// message that has not been seen yet.
func (s *Service) waitBotFatherReply(ctx context.Context, father string, seen map[int]bool) (string, error) {
	deadline := time.Now().Add(60 * time.Second)
	for {
		msgs, err := s.account.History(ctx, father, 20, 0)
		if err == nil {
			// History is newest first; walk oldest-to-newest so the
			// first unseen incoming message is the reply.
			for i := len(msgs) - 1; i >= 0; i-- {
				m := msgs[i]
				if m.Out || seen[m.ID] {
					continue
				}
				seen[m.ID] = true
				return m.Text, nil
			}
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("timed out waiting for @BotFather to reply")
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(s.pollInterval):
		}
	}
}
