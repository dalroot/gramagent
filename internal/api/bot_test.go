package api

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalroot/gramagent/internal/approvals"
	"github.com/dalroot/gramagent/internal/botconn"
	"github.com/dalroot/gramagent/internal/client"
	"github.com/dalroot/gramagent/internal/events"
)

type fakeAccount struct{ sent []string }

func (f *fakeAccount) PeerInfo(ctx context.Context, target string) (client.PeerInfo, error) {
	return client.PeerInfo{ChatID: 777, UserID: 777, IsUser: true}, nil
}
func (f *fakeAccount) Send(ctx context.Context, peer, text string) (int, error) {
	f.sent = append(f.sent, peer+"|"+text)
	return len(f.sent), nil
}
func (f *fakeAccount) Edit(ctx context.Context, peer string, msgID int, text string) error {
	return nil
}
func (f *fakeAccount) History(ctx context.Context, peer string, limit, offsetID int) ([]client.Message, error) {
	return nil, nil
}

func TestBotRoutes(t *testing.T) {
	dir := t.TempDir()
	sink, err := events.New(filepath.Join(dir, "events.jsonl"), 10)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	store, err := approvals.NewStore(filepath.Join(dir, "approvals.json"))
	if err != nil {
		t.Fatal(err)
	}
	settings, err := botconn.NewSettingsStore(filepath.Join(dir, "bot.json"))
	if err != nil {
		t.Fatal(err)
	}
	account := &fakeAccount{}
	svc := botconn.NewService(settings, store, account, sink, filepath.Join(dir, "bot-token.env"))
	srv := New("127.0.0.1:8089", "test-token", nil, sink,
		filepath.Join(dir, "proxy.json"), filepath.Join(dir, "auto-read.json"),
		filepath.Join(dir, "allowlist.json"), filepath.Join(dir, "audit.jsonl"), store, svc)

	rec := doReq(t, srv, http.MethodGet, "/bot/status", "", "test-token")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"connected":false`) {
		t.Fatalf("bot status: %d %s", rec.Code, rec.Body.String())
	}

	// Before a bot exists the card goes from the account.
	rec = doReq(t, srv, http.MethodPost, "/bot/approvals",
		`{"title":"Open a site","destination":"www.example.com","chat":"@owner"}`, "test-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("create approval: %d %s", rec.Code, rec.Body.String())
	}
	out := decode(t, rec)
	approval, _ := out["approval"].(map[string]any)
	id, _ := approval["id"].(string)
	if id == "" || approval["channel"] != "account" || approval["destination"] != "www.example.com" {
		t.Fatalf("unexpected approval: %v", approval)
	}
	if len(account.sent) != 1 || !strings.Contains(account.sent[0], "www.example.com") {
		t.Fatalf("account card must show the destination, sent=%v", account.sent)
	}

	// Decide it and long-poll the result.
	if _, decided := store.HandleReply(777, 1, 777, "تأیید"); !decided {
		t.Fatal("reply must decide the card")
	}
	rec = doReq(t, srv, http.MethodGet, "/bot/approvals/"+id+"?wait=5", "", "test-token")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"approved"`) {
		t.Fatalf("wait approval: %d %s", rec.Code, rec.Body.String())
	}

	rec = doReq(t, srv, http.MethodGet, "/bot/approvals/nope", "", "test-token")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown approval must 404, got %d", rec.Code)
	}

	// No bot connected yet: send must fail clearly, never leak a token.
	rec = doReq(t, srv, http.MethodPost, "/bot/send", `{"text":"hi"}`, "test-token")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("bot send without bot: %d %s", rec.Code, rec.Body.String())
	}
}

func TestBotPanelRoutes(t *testing.T) {
	dir := t.TempDir()
	sink, err := events.New(filepath.Join(dir, "events.jsonl"), 10)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	store, err := approvals.NewStore(filepath.Join(dir, "approvals.json"))
	if err != nil {
		t.Fatal(err)
	}
	settings, err := botconn.NewSettingsStore(filepath.Join(dir, "bot.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc := botconn.NewService(settings, store, &fakeAccount{}, sink, filepath.Join(dir, "bot-token.env"))
	srv := New("127.0.0.1:8089", "test-token", nil, sink,
		filepath.Join(dir, "proxy.json"), filepath.Join(dir, "auto-read.json"),
		filepath.Join(dir, "allowlist.json"), filepath.Join(dir, "audit.jsonl"), store, svc)

	// Tasks register and list without a live bot.
	rec := doReq(t, srv, http.MethodPost, "/bot/tasks", `{"title":"ساخت ویدیو","status":"running"}`, "test-token")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ساخت ویدیو") {
		t.Fatalf("create task: %d %s", rec.Code, rec.Body.String())
	}
	task, _ := decode(t, rec)["task"].(map[string]any)
	rec = doReq(t, srv, http.MethodPost, "/bot/tasks/update",
		`{"id":"`+task["id"].(string)+`","status":"done"}`, "test-token")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"done"`) {
		t.Fatalf("update task: %d %s", rec.Code, rec.Body.String())
	}
	rec = doReq(t, srv, http.MethodGet, "/bot/tasks", "", "test-token")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ساخت ویدیو") {
		t.Fatalf("list tasks: %d %s", rec.Code, rec.Body.String())
	}

	// Settings persist; notifications off suppresses non-urgent notify.
	rec = doReq(t, srv, http.MethodPost, "/bot/settings",
		`{"notifications":false,"approval_timeout_seconds":900,"language":"en"}`, "test-token")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"language":"en"`) {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body.String())
	}
	rec = doReq(t, srv, http.MethodPost, "/bot/notify", `{"text":"خبر"}`, "test-token")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"sent":false`) {
		t.Fatalf("suppressed notify: %d %s", rec.Code, rec.Body.String())
	}

	// Inbox long-poll returns empty with a cursor, never hangs.
	rec = doReq(t, srv, http.MethodGet, "/bot/messages?wait=0&after=0", "", "test-token")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"next_after":0`) {
		t.Fatalf("messages: %d %s", rec.Code, rec.Body.String())
	}
	rec = doReq(t, srv, http.MethodGet, "/bot/approvals", "", "test-token")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"approvals"`) {
		t.Fatalf("pending approvals: %d %s", rec.Code, rec.Body.String())
	}
}
