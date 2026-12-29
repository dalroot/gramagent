package botconn

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dalroot/gramagent/internal/approvals"
	"github.com/dalroot/gramagent/internal/client"
	"github.com/dalroot/gramagent/internal/events"
)

const fakeToken = "123456789:AAFakeTokenForTestsOnly_1234567890"

// fakeBotAPI is an in-memory Telegram Bot API. No test talks to
// Telegram.
type fakeBotAPI struct {
	mu        sync.Mutex
	calls     []string
	sent      []map[string]any
	edits     []map[string]any
	answers   []map[string]any
	updates   []Update
	nextMsgID int
	username  string
	actions   []map[string]any
	commands  []map[string]any
	media     []string
	// sendErr, when set, makes sendMessage fail with this description
	// (for example "chat not found" before the owner starts the bot).
	sendErr string
	// onSendMessage runs under f.mu after a sendMessage; returned
	// updates are queued for the next getUpdates. It must not lock f.
	onSendMessage func(payload map[string]any) []Update
}

func (f *fakeBotAPI) handler(w http.ResponseWriter, r *http.Request) {
	if strings.Contains(r.URL.Path, "/file/bot") {
		_, _ = w.Write([]byte("fake-media-bytes"))
		return
	}
	method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	if strings.HasPrefix(method, "send") && method != "sendMessage" && method != "sendChatAction" {
		_ = r.ParseMultipartForm(1 << 20)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls = append(f.calls, method)
		f.media = append(f.media, method+"|"+r.FormValue("caption"))
		f.nextMsgID++
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{"message_id": f.nextMsgID}})
		return
	}
	var payload map[string]any
	_ = json.NewDecoder(r.Body).Decode(&payload)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, method)
	reply := func(result any) {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": result})
	}
	switch method {
	case "getMe":
		name := f.username
		if name == "" {
			name = "agent_assistant_bot"
		}
		reply(map[string]any{"id": 4242, "is_bot": true, "first_name": "Agent", "username": name})
	case "sendMessage":
		if f.sendErr != "" {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "description": f.sendErr})
			return
		}
		f.nextMsgID++
		f.sent = append(f.sent, payload)
		if f.onSendMessage != nil {
			f.updates = append(f.updates, f.onSendMessage(payload)...)
		}
		reply(map[string]any{"message_id": f.nextMsgID, "chat": map[string]any{"id": payload["chat_id"], "type": "private"}, "date": 1})
	case "editMessageText":
		f.edits = append(f.edits, payload)
		reply(map[string]any{"message_id": payload["message_id"]})
	case "answerCallbackQuery":
		f.answers = append(f.answers, payload)
		reply(true)
	case "sendChatAction":
		f.actions = append(f.actions, payload)
		reply(true)
	case "setMyCommands":
		f.commands = append(f.commands, payload)
		reply(true)
	case "getFile":
		reply(map[string]any{"file_id": payload["file_id"], "file_path": "photos/file_1.jpg"})
	case "getUpdates":
		allowed, _ := payload["allowed_updates"].([]any)
		if len(allowed) != 2 {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "description": "allowed_updates must include message and callback_query"})
			return
		}
		updates := f.updates
		f.updates = nil
		if updates == nil {
			updates = []Update{}
		}
		reply(updates)
	default:
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "description": "unknown method"})
	}
}

// fakeAccount is the AgentGram account surface: approval cards,
// edits, and a scripted @BotFather conversation.
type fakeAccount struct {
	mu        sync.Mutex
	sent      []string
	edits     []string
	nextMsgID int
	// onCard runs after an approval card is sent, so tests can
	// simulate the user's «تأیید»/«رد» reply.
	onCard func(chat string, msgID int, text string)
	// fatherReplies are BotFather's scripted incoming messages,
	// revealed one per agent message to @BotFather.
	fatherReplies []string
	fatherHistory []client.Message
	fatherNextID  int
}

func (f *fakeAccount) PeerInfo(ctx context.Context, target string) (client.PeerInfo, error) {
	return client.PeerInfo{ChatID: 777, UserID: 777, IsUser: true}, nil
}

func (f *fakeAccount) Send(ctx context.Context, peer, text string) (int, error) {
	f.mu.Lock()
	f.nextMsgID++
	id := f.nextMsgID
	f.sent = append(f.sent, peer+"|"+text)
	if peer == "@BotFather" {
		f.fatherNextID++
		f.fatherHistory = append([]client.Message{{ID: 1000 + f.fatherNextID, Text: text, Out: true, ChatID: 93372553}}, f.fatherHistory...)
		if len(f.fatherReplies) > 0 {
			reply := f.fatherReplies[0]
			f.fatherReplies = f.fatherReplies[1:]
			f.fatherNextID++
			f.fatherHistory = append([]client.Message{{ID: 1000 + f.fatherNextID, Text: reply, Out: false, ChatID: 93372553}}, f.fatherHistory...)
		}
	}
	onCard := f.onCard
	f.mu.Unlock()
	if onCard != nil && peer != "@BotFather" {
		go onCard(peer, id, text)
	}
	return id, nil
}

func (f *fakeAccount) Edit(ctx context.Context, peer string, msgID int, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.edits = append(f.edits, fmt.Sprintf("%s|%d|%s", peer, msgID, text))
	return nil
}

func (f *fakeAccount) History(ctx context.Context, peer string, limit, offsetID int) ([]client.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]client.Message, len(f.fatherHistory))
	copy(out, f.fatherHistory)
	return out, nil
}

func newTestService(t *testing.T) (*Service, *fakeBotAPI, *fakeAccount, string) {
	t.Helper()
	dir := t.TempDir()
	fake := &fakeBotAPI{}
	srv := httptest.NewServer(http.HandlerFunc(fake.handler))
	t.Cleanup(srv.Close)
	settings, err := NewSettingsStore(filepath.Join(dir, "bot.json"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := approvals.NewStore(filepath.Join(dir, "approvals.json"))
	if err != nil {
		t.Fatal(err)
	}
	sink, err := events.New(filepath.Join(dir, "events.jsonl"), 50)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	account := &fakeAccount{}
	svc := NewService(settings, store, account, sink, filepath.Join(dir, "bot-token.env"))
	svc.botAPIBase = srv.URL
	svc.pollInterval = time.Millisecond
	// The owner approves the connect card by clicking its glass button.
	fake.onSendMessage = queueCardClicks(777, "approve")
	// The user approves every account card by replying «تأیید».
	account.onCard = func(chat string, msgID int, text string) {
		svc.HandleAccountMessage(context.Background(), events.Event{
			ChatID: 777, FromID: 777, ReplyTo: msgID, Text: "تأیید",
		})
	}
	return svc, fake, account, dir
}

// queueCardClicks builds an onSendMessage hook that clicks the
// connect card's glass button as fromID with verb approve/deny.
// Other sends queue nothing.
func queueCardClicks(fromID int64, verb string) func(map[string]any) []Update {
	return func(payload map[string]any) []Update {
		text, _ := payload["text"].(string)
		if !strings.Contains(text, "اتصال ربات موجود") {
			return nil
		}
		markup, _ := payload["reply_markup"].(map[string]any)
		keyboard, _ := markup["inline_keyboard"].([]any)
		if len(keyboard) != 1 {
			return nil
		}
		row, _ := keyboard[0].([]any)
		for _, raw := range row {
			btn, _ := raw.(map[string]any)
			data, _ := btn["callback_data"].(string)
			if strings.HasPrefix(data, verb+":") {
				chatID, _ := payload["chat_id"].(float64)
				return []Update{{UpdateID: 100, CallbackQuery: &CallbackQuery{
					ID: "cb-connect", From: BotUser{ID: fromID}, Data: data,
					Message: &BotMessage{MessageID: 1, Chat: BotChat{ID: int64(chatID), Type: "private"}},
				}}}
			}
		}
		return nil
	}
}

func TestConnectExistingWithApprovalCard(t *testing.T) {
	svc, fake, account, dir := newTestService(t)
	tokenFile := filepath.Join(dir, "existing.env")
	if err := os.WriteFile(tokenFile, []byte("BOT_TOKEN="+fakeToken+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := svc.ConnectExisting(context.Background(), tokenFile, 777, "@owner")
	if err != nil {
		t.Fatal(err)
	}
	if !st.Connected || st.Username != "agent_assistant_bot" || st.BotID != 4242 || st.OwnerChatID != 777 {
		t.Fatalf("unexpected status: %+v", st)
	}
	if len(fake.calls) == 0 || fake.calls[0] != "getMe" {
		t.Fatalf("getMe must verify the token first, calls=%v", fake.calls)
	}
	if len(account.sent) != 0 {
		t.Fatalf("connect card must come from the bot, not the account, sent=%v", account.sent)
	}
	fake.mu.Lock()
	if len(fake.sent) != 1 || !strings.Contains(fmt.Sprint(fake.sent[0]["text"]), "اتصال ربات موجود") {
		t.Fatalf("glass card from the bot must precede connecting, sent=%v", fake.sent)
	}
	markup, _ := fake.sent[0]["reply_markup"].(map[string]any)
	keyboard, _ := markup["inline_keyboard"].([]any)
	if len(keyboard) != 1 {
		t.Fatalf("connect card must carry glass buttons, sent=%v", fake.sent[0])
	}
	row, _ := keyboard[0].([]any)
	if len(row) != 2 {
		t.Fatalf("connect card must have approve and deny buttons, row=%v", row)
	}
	if len(fake.edits) != 1 || !strings.Contains(fmt.Sprint(fake.edits[0]["text"]), "✅ تأیید شد") {
		t.Fatalf("card must be edited in place after approval, edits=%v", fake.edits)
	}
	if _, hasMarkup := fake.edits[0]["reply_markup"]; hasMarkup {
		t.Fatal("edit must remove the glass buttons")
	}
	fake.mu.Unlock()
	info, err := os.Stat(filepath.Join(dir, "bot-token.env"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("token file must be 0600, got %v", info.Mode().Perm())
	}
	settingsData, err := os.ReadFile(filepath.Join(dir, "bot.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(settingsData), fakeToken) {
		t.Fatal("settings file must never hold the token")
	}
}

func TestConnectExistingDenied(t *testing.T) {
	svc, fake, _, dir := newTestService(t)
	fake.onSendMessage = queueCardClicks(777, "deny")
	tokenFile := filepath.Join(dir, "existing.env")
	if err := os.WriteFile(tokenFile, []byte(fakeToken), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConnectExisting(context.Background(), tokenFile, 777, "@owner"); err == nil {
		t.Fatal("denied approval must stop connecting")
	}
	if svc.Status().Connected {
		t.Fatal("bot must not be connected after denial")
	}
	if _, err := os.Stat(filepath.Join(dir, "bot-token.env")); !os.IsNotExist(err) {
		t.Fatal("denied connect must not store the token")
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.edits) != 1 || !strings.Contains(fmt.Sprint(fake.edits[0]["text"]), "❌ رد شد") {
		t.Fatalf("denied card must be edited in place, edits=%v", fake.edits)
	}
}

func TestConnectExistingNonOwnerClickIgnored(t *testing.T) {
	svc, fake, _, dir := newTestService(t)
	stranger := queueCardClicks(999, "approve")
	owner := queueCardClicks(777, "approve")
	fake.onSendMessage = func(payload map[string]any) []Update {
		updates := stranger(payload)
		for i := range updates {
			updates[i].UpdateID = 100
		}
		own := owner(payload)
		for i := range own {
			own[i].UpdateID = 101
		}
		return append(updates, own...)
	}
	tokenFile := filepath.Join(dir, "existing.env")
	if err := os.WriteFile(tokenFile, []byte(fakeToken), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := svc.ConnectExisting(context.Background(), tokenFile, 777, "@owner")
	if err != nil {
		t.Fatal(err)
	}
	if !st.Connected || st.OwnerChatID != 777 {
		t.Fatalf("owner click after stranger click must connect: %+v", st)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.answers) != 2 {
		t.Fatalf("both clicks must be answered, answers=%v", fake.answers)
	}
	if !strings.Contains(fmt.Sprint(fake.answers[0]["text"]), "فقط مالک") {
		t.Fatalf("stranger click must be told owner-only, answers=%v", fake.answers)
	}
}

func TestConnectExistingBotNotStarted(t *testing.T) {
	svc, fake, _, dir := newTestService(t)
	fake.sendErr = "Bad Request: chat not found"
	tokenFile := filepath.Join(dir, "existing.env")
	if err := os.WriteFile(tokenFile, []byte(fakeToken), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := svc.ConnectExisting(context.Background(), tokenFile, 777, "@owner")
	if err == nil || !strings.Contains(err.Error(), "https://t.me/agent_assistant_bot") {
		t.Fatalf("not-started error must carry the bot link, err=%v", err)
	}
	if svc.Status().Connected {
		t.Fatal("failed card delivery must not connect the bot")
	}
	if _, err := os.Stat(filepath.Join(dir, "bot-token.env")); !os.IsNotExist(err) {
		t.Fatal("failed card delivery must not store the token")
	}
	if _, err := os.Stat(filepath.Join(dir, "bot.json")); err == nil {
		data, _ := os.ReadFile(filepath.Join(dir, "bot.json"))
		if strings.Contains(string(data), `"connected": true`) {
			t.Fatal("failed card delivery must not store a connected bot")
		}
	}
}

func TestConnectExistingCardExpired(t *testing.T) {
	svc, fake, _, dir := newTestService(t)
	fake.onSendMessage = nil // owner never clicks
	svc.setupApprovalTimeout = 50 * time.Millisecond
	tokenFile := filepath.Join(dir, "existing.env")
	if err := os.WriteFile(tokenFile, []byte(fakeToken), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConnectExisting(context.Background(), tokenFile, 777, "@owner"); err == nil {
		t.Fatal("expired card must stop connecting")
	}
	if svc.Status().Connected {
		t.Fatal("expired card must not connect the bot")
	}
	if _, err := os.Stat(filepath.Join(dir, "bot-token.env")); !os.IsNotExist(err) {
		t.Fatal("expired card must not store the token")
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.edits) != 1 || !strings.Contains(fmt.Sprint(fake.edits[0]["text"]), "⏰ منقضی شد") {
		t.Fatalf("expired card must be edited in place, edits=%v", fake.edits)
	}
}

func TestCreateBotViaBotFather(t *testing.T) {
	svc, _, account, _ := newTestService(t)
	account.fatherReplies = []string{
		"Alright, a new bot. How are we going to call it?",
		"Good. Now let's choose a username for your bot.",
		"Done! Congratulations on your new bot.\nUse this token to access the HTTP API:\n" + fakeToken,
	}
	st, err := svc.CreateBot(context.Background(), "Agent Assistant", "agent_assistant_bot", 777, "@owner", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Connected || st.Username != "agent_assistant_bot" {
		t.Fatalf("unexpected status: %+v", st)
	}
	joined := strings.Join(account.sent, "\n")
	for _, want := range []string{"ساخت ربات جدید", "چون هنوز رباتی ساخته نشده، این کارت دکمهٔ شیشه‌ای ندارد", "/newbot", "Agent Assistant", "agent_assistant_bot"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in account sends:\n%s", want, joined)
		}
	}
}

func TestCreateBotUsernameTakenNeedsNewSuggestionAndCard(t *testing.T) {
	svc, _, account, _ := newTestService(t)
	account.fatherReplies = []string{
		"Alright, a new bot. How are we going to call it?",
		"Good. Now let's choose a username for your bot.",
		"Sorry, this username is already taken. Please try something different.",
		"Alright, a new bot. How are we going to call it?",
		"Good. Now let's choose a username for your bot.",
		"Done! Use this token:\n" + fakeToken,
	}
	suggest := func(taken string) (string, error) {
		if taken != "agent_assistant_bot" {
			t.Fatalf("suggest got taken=%q", taken)
		}
		return "agent_helper_bot", nil
	}
	st, err := svc.CreateBot(context.Background(), "Agent Assistant", "agent_assistant_bot", 777, "@owner", suggest)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Connected {
		t.Fatalf("unexpected status: %+v", st)
	}
	cards := 0
	for _, s := range account.sent {
		if strings.Contains(s, "ساخت ربات جدید") {
			cards++
		}
	}
	if cards != 2 {
		t.Fatalf("username fix must get a fresh approval card, cards=%d", cards)
	}
}

func connectTestBot(t *testing.T, svc *Service, dir string) {
	t.Helper()
	tokenFile := filepath.Join(dir, "existing.env")
	if err := os.WriteFile(tokenFile, []byte(fakeToken), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConnectExisting(context.Background(), tokenFile, 777, "@owner"); err != nil {
		t.Fatal(err)
	}
}

func TestBotApprovalCardGlassButtonsAndCallbackEdit(t *testing.T) {
	svc, fake, _, dir := newTestService(t)
	connectTestBot(t, svc, dir)

	req, err := svc.RequestApproval(context.Background(), "باز کردن سایت", "فقط صفحهٔ اول", "www.example.com", "", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if req.Channel != "bot" || req.MessageID == 0 {
		t.Fatalf("unexpected request: %+v", req)
	}
	fake.mu.Lock()
	sent := fake.sent[len(fake.sent)-1]
	fake.mu.Unlock()
	markup, _ := sent["reply_markup"].(map[string]any)
	keyboard, _ := markup["inline_keyboard"].([]any)
	if len(keyboard) != 1 {
		t.Fatalf("card must carry glass buttons, sent=%v", sent)
	}
	if !strings.Contains(fmt.Sprint(sent["text"]), "www.example.com") {
		t.Fatalf("card must show the exact destination, sent=%v", sent)
	}

	// A non-owner click must not decide the card.
	bot, set, err := svc.botClient()
	if err != nil {
		t.Fatal(err)
	}
	svc.handleUpdate(context.Background(), bot, set, Update{UpdateID: 1, CallbackQuery: &CallbackQuery{
		ID: "cb1", From: BotUser{ID: 999}, Data: "approve:" + req.ID,
		Message: &BotMessage{MessageID: req.MessageID, Chat: BotChat{ID: 777, Type: "private"}},
	}})
	got, err := svc.GetApproval(req.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != approvals.StatusPending {
		t.Fatalf("non-owner click decided the card: %+v", got)
	}

	// The owner's click decides it and edits the card in place.
	done := make(chan approvals.Request, 1)
	go func() {
		waited, _ := svc.WaitApproval(context.Background(), req.ID, 5*time.Second)
		done <- waited
	}()
	svc.handleUpdate(context.Background(), bot, set, Update{UpdateID: 2, CallbackQuery: &CallbackQuery{
		ID: "cb2", From: BotUser{ID: 777}, Data: "approve:" + req.ID,
		Message: &BotMessage{MessageID: req.MessageID, Chat: BotChat{ID: 777, Type: "private"}},
	}})
	select {
	case waited := <-done:
		if waited.Status != approvals.StatusApproved {
			t.Fatalf("long-poll returned %+v", waited)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("long-poll did not return after approval")
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	// edits[0]/answers[0] are the connect card's own click.
	if len(fake.edits) != 2 || !strings.Contains(fmt.Sprint(fake.edits[1]["text"]), "✅ تأیید شد") {
		t.Fatalf("card must be edited in place with the decision, edits=%v", fake.edits)
	}
	if _, hasMarkup := fake.edits[1]["reply_markup"]; hasMarkup {
		t.Fatal("edit must remove the glass buttons")
	}
	if len(fake.answers) != 3 {
		t.Fatalf("both clicks must be answered, answers=%v", fake.answers)
	}
}

func TestRuntimeOwnerOnlyMessagesBecomeEvents(t *testing.T) {
	svc, fake, _, dir := newTestService(t)
	connectTestBot(t, svc, dir)
	bot, set, err := svc.botClient()
	if err != nil {
		t.Fatal(err)
	}
	// Owner message: recorded as an event for real-time chat.
	svc.handleUpdate(context.Background(), bot, set, Update{UpdateID: 1, Message: &BotMessage{
		MessageID: 10, From: &BotUser{ID: 777, FirstName: "Owner"},
		Chat: BotChat{ID: 777, Type: "private"}, Date: 1700000000, Text: "سلام",
	}})
	// Stranger message: ignored entirely.
	svc.handleUpdate(context.Background(), bot, set, Update{UpdateID: 2, Message: &BotMessage{
		MessageID: 11, From: &BotUser{ID: 999},
		Chat: BotChat{ID: 999, Type: "private"}, Date: 1700000000, Text: "دستور",
	}})
	recent := svc.sink.Recent(10)
	if len(recent) != 1 || recent[0].Type != "bot_message" || recent[0].Text != "سلام" {
		t.Fatalf("only the owner message may become an event, got %+v", recent)
	}

	// getUpdates must ask for message + callback_query.
	fake.mu.Lock()
	fake.updates = []Update{{UpdateID: 5}}
	fake.mu.Unlock()
	updates, err := bot.GetUpdates(context.Background(), 0, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if len(updates) != 1 {
		t.Fatalf("unexpected updates: %+v", updates)
	}
}

func TestApprovalExpiry(t *testing.T) {
	svc, fake, _, dir := newTestService(t)
	connectTestBot(t, svc, dir)
	req, err := svc.RequestApproval(context.Background(), "کار حساس", "", "", "", time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	svc.ExpireDue(context.Background())
	got, err := svc.GetApproval(req.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != approvals.StatusExpired {
		t.Fatalf("request must expire, got %+v", got)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.edits) != 2 || !strings.Contains(fmt.Sprint(fake.edits[1]["text"]), "منقضی شد") {
		t.Fatalf("expired card must be edited in place, edits=%v", fake.edits)
	}
}

func TestUsernameSuggestionAndValidation(t *testing.T) {
	if got := SuggestUsername("Luna Agent"); got != "luna_agent_bot" {
		t.Fatalf("SuggestUsername = %q", got)
	}
	if got := SuggestUsername(""); got != "agent_bot" {
		t.Fatalf("SuggestUsername empty = %q", got)
	}
	for _, ok := range []string{"agent_bot", "@AgentAssistantBot", "a1_bot"} {
		if !ValidBotUsername(ok) {
			t.Fatalf("%q must be valid", ok)
		}
	}
	for _, bad := range []string{"agent", "ab", "agent-assistant-bot", "1agent_bot", ""} {
		if ValidBotUsername(bad) {
			t.Fatalf("%q must be invalid", bad)
		}
	}
	if ParseToken("token: "+fakeToken+" done") != fakeToken {
		t.Fatal("ParseToken must extract the token")
	}
}
