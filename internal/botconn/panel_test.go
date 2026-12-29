package botconn

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func ownerMsg(id int, text string) Update {
	return Update{UpdateID: int64(id), Message: &BotMessage{
		MessageID: id, From: &BotUser{ID: 777, FirstName: "Owner"},
		Chat: BotChat{ID: 777, Type: "private"}, Date: 1700000000, Text: text,
	}}
}

func ownerCallback(id, data string, msgID int, msgText string) Update {
	return Update{CallbackQuery: &CallbackQuery{
		ID: id, From: BotUser{ID: 777}, Data: data,
		Message: &BotMessage{MessageID: msgID, Chat: BotChat{ID: 777, Type: "private"}, Text: msgText},
	}}
}

func TestPanelChatLongPollReplyTypingEdit(t *testing.T) {
	svc, fake, _, dir := newTestService(t)
	connectTestBot(t, svc, dir)
	bot, set, err := svc.botClient()
	if err != nil {
		t.Fatal(err)
	}
	// Owner chat becomes an event the agent long-polls.
	done := make(chan []BotEvent, 1)
	go func() { done <- svc.WaitBotEvents(context.Background(), 0, 5*time.Second) }()
	time.Sleep(20 * time.Millisecond)
	svc.handleUpdate(context.Background(), bot, set, ownerMsg(10, "سلام ایجنت"))
	select {
	case evs := <-done:
		if len(evs) != 1 || evs[0].Type != "message" || evs[0].Text != "سلام ایجنت" {
			t.Fatalf("long-poll events: %+v", evs)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("long-poll did not return the owner message")
	}
	// Cursor: nothing after the last event.
	if evs := svc.WaitBotEvents(context.Background(), 1, 50*time.Millisecond); len(evs) != 0 {
		t.Fatalf("events after cursor: %+v", evs)
	}
	// Reply (threaded), typing and edit go through the Bot API.
	msgID, err := svc.Reply(context.Background(), "سلام جاسمب", 10)
	if err != nil || msgID == 0 {
		t.Fatalf("reply: %d %v", msgID, err)
	}
	if err := svc.Typing(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := svc.EditBotMessage(context.Background(), msgID, "سلام جاسمب ✅"); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	last := fake.sent[len(fake.sent)-1]
	if _, ok := last["reply_parameters"]; !ok {
		t.Fatalf("reply must be threaded, sent=%v", last)
	}
	if len(fake.actions) != 1 || fake.actions[0]["action"] != "typing" {
		t.Fatalf("typing action: %v", fake.actions)
	}
	if len(fake.edits) != 2 || !strings.Contains(fake.edits[1]["text"].(string), "✅") {
		t.Fatalf("edit: %v", fake.edits)
	}
	// Commands were registered at setup.
	if len(fake.commands) == 0 {
		t.Fatal("setMyCommands must run at setup")
	}
}

func TestPanelMediaInAndOut(t *testing.T) {
	svc, fake, _, dir := newTestService(t)
	connectTestBot(t, svc, dir)
	bot, set, err := svc.botClient()
	if err != nil {
		t.Fatal(err)
	}
	// Owner photo: downloaded into the data dir, event carries path.
	svc.handleUpdate(context.Background(), bot, set, Update{Message: &BotMessage{
		MessageID: 20, From: &BotUser{ID: 777}, Chat: BotChat{ID: 777, Type: "private"},
		Date: 1700000000, Caption: "این عکس",
		Photo: []BotFile{{FileID: "small"}, {FileID: "big"}},
	}})
	evs := svc.WaitBotEvents(context.Background(), 0, time.Second)
	if len(evs) != 1 || evs[0].Type != "media" || evs[0].MediaKind != "photo" || evs[0].Caption != "این عکس" {
		t.Fatalf("media event: %+v", evs)
	}
	data, err := os.ReadFile(evs[0].MediaPath)
	if err != nil || string(data) != "fake-media-bytes" {
		t.Fatalf("downloaded media: %q %v", data, err)
	}
	if info, _ := os.Stat(evs[0].MediaPath); info.Mode().Perm() != 0o600 {
		t.Fatalf("media file must be 0600, got %v", info.Mode().Perm())
	}
	// Agent sends media back, only from allowed directories.
	svc.ConfigurePanel("", []string{dir})
	img := filepath.Join(dir, "out.jpg")
	if err := os.WriteFile(img, []byte("jpeg"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SendMediaFile(context.Background(), img, "نتیجه", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SendMediaFile(context.Background(), "/etc/hostname", "", "document"); err == nil {
		t.Fatal("media outside allowed dirs must be refused")
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.media) != 1 || fake.media[0] != "sendPhoto|نتیجه" {
		t.Fatalf("sent media: %v", fake.media)
	}
}

func TestPanelMenuCommandsAndCallbacks(t *testing.T) {
	svc, fake, _, dir := newTestService(t)
	connectTestBot(t, svc, dir)
	bot, set, err := svc.botClient()
	if err != nil {
		t.Fatal(err)
	}
	svc.handleUpdate(context.Background(), bot, set, ownerMsg(30, "/start"))
	svc.handleUpdate(context.Background(), bot, set, ownerCallback("c1", "menu:status", 31, "منو"))
	svc.handleUpdate(context.Background(), bot, set, ownerCallback("c2", "menu:main", 31, "وضعیت"))
	fake.mu.Lock()
	sentText := fake.sent[len(fake.sent)-1]["text"].(string)
	edits := append([]map[string]any(nil), fake.edits...)
	fake.mu.Unlock()
	if !strings.Contains(sentText, "پنل کنترل ایجنت") {
		t.Fatalf("/start must show the main menu, sent=%q", sentText)
	}
	// edits[0] is the connect card's decided edit.
	if len(edits) != 3 || !strings.Contains(edits[1]["text"].(string), "وضعیت") ||
		!strings.Contains(edits[2]["text"].(string), "پنل کنترل ایجنت") {
		t.Fatalf("menu callbacks must edit in place, edits=%v", edits)
	}
	if _, ok := edits[1]["reply_markup"]; !ok {
		t.Fatal("menu edit must keep glass buttons")
	}
	evs := svc.WaitBotEvents(context.Background(), 0, time.Second)
	if len(evs) != 3 || evs[0].Type != "command" || evs[1].Type != "callback" {
		t.Fatalf("menu events: %+v", evs)
	}
}

func TestPanelTaskControl(t *testing.T) {
	svc, fake, _, dir := newTestService(t)
	connectTestBot(t, svc, dir)
	bot, set, err := svc.botClient()
	if err != nil {
		t.Fatal(err)
	}
	task, err := svc.CreateTask(context.Background(), "ساخت ویدیو", "running", "")
	if err != nil {
		t.Fatal(err)
	}
	// Owner opens /tasks and pauses, resumes, then cancels.
	svc.handleUpdate(context.Background(), bot, set, ownerMsg(40, "/tasks"))
	svc.handleUpdate(context.Background(), bot, set, ownerCallback("t1", "task:pause:"+task.ID, 41, "کارها"))
	if got := svc.Tasks()[0].Status; got != "paused" {
		t.Fatalf("pause: %s", got)
	}
	svc.handleUpdate(context.Background(), bot, set, ownerCallback("t2", "task:resume:"+task.ID, 41, "کارها"))
	if got := svc.Tasks()[0].Status; got != "running" {
		t.Fatalf("resume: %s", got)
	}
	// Agent status change edits the visible task message.
	if _, err := svc.UpdateTask(context.Background(), task.ID, "done", "تمام شد"); err != nil {
		t.Fatal(err)
	}
	evs := svc.WaitBotEvents(context.Background(), 0, time.Second)
	var actions []string
	for _, ev := range evs {
		if ev.Type == "task_action" {
			actions = append(actions, ev.Action+":"+ev.TaskID)
		}
	}
	if len(actions) != 2 || actions[0] != "pause:"+task.ID || actions[1] != "resume:"+task.ID {
		t.Fatalf("task action events: %v", actions)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	foundDone := false
	for _, e := range fake.edits {
		if strings.Contains(e["text"].(string), "done") {
			foundDone = true
		}
	}
	if !foundDone {
		t.Fatalf("task status change must edit the panel message, edits=%v", fake.edits)
	}
}

func TestPanelSettingsAndNotifySuppression(t *testing.T) {
	svc, fake, _, dir := newTestService(t)
	connectTestBot(t, svc, dir)
	bot, set, err := svc.botClient()
	if err != nil {
		t.Fatal(err)
	}
	// Notify with an ack button; the click becomes an event.
	_, sent, err := svc.Notify(context.Background(), "کار تمام شد", false, []NotifyButton{{Text: "دیدم", Action: "ack"}})
	if err != nil || !sent {
		t.Fatalf("notify: sent=%v err=%v", sent, err)
	}
	fake.mu.Lock()
	markup := fake.sent[len(fake.sent)-1]["reply_markup"].(map[string]any)
	kb := markup["inline_keyboard"].([]any)
	cbData := kb[0].([]any)[0].(map[string]any)["callback_data"].(string)
	fake.mu.Unlock()
	svc.handleUpdate(context.Background(), bot, set, ownerCallback("n1", cbData, 50, "کار تمام شد"))
	// Turn notifications off from the settings menu.
	svc.handleUpdate(context.Background(), bot, set, ownerCallback("s1", "settings:notifications", 51, "تنظیمات"))
	if svc.PanelSettings().Notifications {
		t.Fatal("settings callback must turn notifications off")
	}
	_, sent, err = svc.Notify(context.Background(), "خبر عادی", false, nil)
	if err != nil || sent {
		t.Fatalf("notify must be suppressed when off: sent=%v err=%v", sent, err)
	}
	_, sent, err = svc.Notify(context.Background(), "خبر فوری", true, nil)
	if err != nil || !sent {
		t.Fatalf("urgent notify must go through: sent=%v err=%v", sent, err)
	}
	// Timeout and language cycle and persist.
	svc.handleUpdate(context.Background(), bot, set, ownerCallback("s2", "settings:timeout", 51, "تنظیمات"))
	svc.handleUpdate(context.Background(), bot, set, ownerCallback("s3", "settings:language", 51, "تنظیمات"))
	got := svc.PanelSettings()
	if got.ApprovalTimeoutSec != 900 || got.Language != "en" {
		t.Fatalf("settings: %+v", got)
	}
	info, err := os.Stat(filepath.Join(dir, "bot-panel.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("panel state must persist 0600: %v %v", info, err)
	}
	evs := svc.WaitBotEvents(context.Background(), 0, time.Second)
	foundAck := false
	for _, ev := range evs {
		if ev.Action == "notify:ack" {
			foundAck = true
		}
	}
	if !foundAck {
		t.Fatalf("notify ack event missing: %+v", evs)
	}
}

func TestPanelPairingCodeAndStrangerIgnored(t *testing.T) {
	svc, fake, account, _ := newTestService(t)
	account.fatherReplies = []string{
		"Alright, a new bot. How are we going to call it?",
		"Good. Now let's choose a username for your bot.",
		"Done! Use this token:\n" + fakeToken,
	}
	// No owner id on a newly created bot: setup returns a one-time
	// pairing code (the pre-bot card is a reply card; glass cards
	// start once the bot exists and the owner is paired).
	st, err := svc.CreateBot(context.Background(), "Agent Assistant", "agent_assistant_bot", 0, "@owner", nil)
	if err != nil {
		t.Fatal(err)
	}
	if st.Paired || st.PairingCode == "" {
		t.Fatalf("setup without owner must return a pairing code: %+v", st)
	}
	bot, set, err := svc.botClient()
	if err != nil {
		t.Fatal(err)
	}
	// Wrong code and stranger chat: no reply, no event, no pairing.
	svc.handleUpdate(context.Background(), bot, set, Update{Message: &BotMessage{
		MessageID: 1, From: &BotUser{ID: 999}, Chat: BotChat{ID: 999, Type: "private"},
		Date: 1700000000, Text: "WRONGCODE123",
	}})
	if svc.Status().Paired {
		t.Fatal("wrong code must not pair")
	}
	// The real code pairs its sender as the only owner.
	svc.handleUpdate(context.Background(), bot, svc.settings.Get(), Update{Message: &BotMessage{
		MessageID: 2, From: &BotUser{ID: 555}, Chat: BotChat{ID: 555, Type: "private"},
		Date: 1700000000, Text: "/pair " + st.PairingCode,
	}})
	after := svc.Status()
	if !after.Paired || after.OwnerChatID != 555 || after.PairingCode != "" {
		t.Fatalf("pairing: %+v", after)
	}
	// After pairing a stranger still gets nothing.
	svc.handleUpdate(context.Background(), bot, svc.settings.Get(), Update{Message: &BotMessage{
		MessageID: 3, From: &BotUser{ID: 999}, Chat: BotChat{ID: 999, Type: "private"},
		Date: 1700000000, Text: "سلام",
	}})
	evs := svc.WaitBotEvents(context.Background(), 0, time.Second)
	if len(evs) != 1 || evs[0].Type != "paired" || evs[0].FromID != 555 {
		t.Fatalf("only the pairing event may exist: %+v", evs)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.sent) != 1 || !strings.Contains(fake.sent[0]["text"].(string), "جفت شدی") {
		t.Fatalf("only the paired owner gets a reply, sent=%v", fake.sent)
	}
}

func TestPanelPendingApprovalsInMenu(t *testing.T) {
	svc, fake, _, dir := newTestService(t)
	connectTestBot(t, svc, dir)
	bot, set, err := svc.botClient()
	if err != nil {
		t.Fatal(err)
	}
	req, err := svc.RequestApproval(context.Background(), "باز کردن سایت", "", "www.example.com", "", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if pending := svc.PendingApprovals(); len(pending) != 1 || pending[0].ID != req.ID {
		t.Fatalf("pending: %+v", pending)
	}
	svc.handleUpdate(context.Background(), bot, set, ownerMsg(60, "/approvals"))
	fake.mu.Lock()
	menu := fake.sent[len(fake.sent)-1]
	fake.mu.Unlock()
	if !strings.Contains(menu["text"].(string), "باز کردن سایت") {
		t.Fatalf("approvals menu must list the card: %v", menu)
	}
	// Decide from the menu; the list refreshes empty.
	svc.handleUpdate(context.Background(), bot, set, ownerCallback("a1", "approve:"+req.ID, 61, "🔐 تأییدهای در انتظار\n• باز کردن سایت"))
	got, err := svc.GetApproval(req.ID)
	if err != nil || got.Status != "approved" {
		t.Fatalf("menu approval: %+v %v", got, err)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	lastEdit := fake.edits[len(fake.edits)-1]["text"].(string)
	if !strings.Contains(lastEdit, "تأیید در انتظاری نیست") {
		t.Fatalf("approvals menu must refresh after decision, edit=%q", lastEdit)
	}
}
