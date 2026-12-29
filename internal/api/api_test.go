package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalroot/gramagent/internal/events"
)

func testServer(t *testing.T) (*Server, *events.Sink, string) {
	t.Helper()
	dir := t.TempDir()
	sink, err := events.New(filepath.Join(dir, "events.jsonl"), 10)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	srv := New("127.0.0.1:8089", "test-token", nil, sink,
		filepath.Join(dir, "proxy.json"), filepath.Join(dir, "auto-read.json"),
		filepath.Join(dir, "allowlist.json"), filepath.Join(dir, "audit.jsonl"), nil, nil)
	return srv, sink, dir
}

func doReq(t *testing.T, srv *Server, method, path, body, token string) *httptest.ResponseRecorder {
	t.Helper()
	var r *strings.Reader
	if body != "" {
		r = strings.NewReader(body)
	} else {
		r = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, r)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	srv.srv.Handler.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("response is not JSON: %v (%s)", err, rec.Body.String())
	}
	return out
}

func TestAuthMiddleware(t *testing.T) {
	srv, _, _ := testServer(t)
	for _, tc := range []struct {
		name  string
		token string
		want  int
	}{
		{"no token", "", http.StatusUnauthorized},
		{"wrong token", "nope", http.StatusUnauthorized},
		{"correct token", "test-token", http.StatusOK},
	} {
		rec := doReq(t, srv, "GET", "/auto-read", "", tc.token)
		if rec.Code != tc.want {
			t.Errorf("%s: got HTTP %d, want %d", tc.name, rec.Code, tc.want)
		}
		if tc.want == http.StatusUnauthorized {
			out := decode(t, rec)
			if out["ok"] != false {
				t.Errorf("%s: error response must have ok=false", tc.name)
			}
		}
	}
}

func TestAutoReadHandlers(t *testing.T) {
	srv, _, _ := testServer(t)
	// Default is on (no file yet).
	rec := doReq(t, srv, "GET", "/auto-read", "", "test-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /auto-read: HTTP %d", rec.Code)
	}
	if decode(t, rec)["auto_read"].(map[string]any)["enabled"] != true {
		t.Fatalf("default auto-read must be on: %s", rec.Body.String())
	}
	// Turn it off, then on again.
	rec = doReq(t, srv, "POST", "/auto-read", `{"enabled":false}`, "test-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /auto-read off: HTTP %d (%s)", rec.Code, rec.Body.String())
	}
	rec = doReq(t, srv, "GET", "/auto-read", "", "test-token")
	if decode(t, rec)["auto_read"].(map[string]any)["enabled"] != false {
		t.Fatalf("auto-read must be off after POST: %s", rec.Body.String())
	}
	// Missing enabled field is a 400.
	rec = doReq(t, srv, "POST", "/auto-read", `{}`, "test-token")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST /auto-read without enabled: got HTTP %d, want 400", rec.Code)
	}
	// Wrong method is a 405.
	rec = doReq(t, srv, "DELETE", "/auto-read", "", "test-token")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("DELETE /auto-read: got HTTP %d, want 405", rec.Code)
	}
}

func TestProxyHandlers(t *testing.T) {
	srv, _, _ := testServer(t)
	rec := doReq(t, srv, "GET", "/proxy", "", "test-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /proxy: HTTP %d", rec.Code)
	}
	proxy := decode(t, rec)["proxy"].(map[string]any)
	if proxy["type"] != "none" {
		t.Fatalf("default proxy must be none, got %v", proxy["type"])
	}
	// Invalid proxy type is a 400 and never leaks the secret.
	rec = doReq(t, srv, "POST", "/proxy", `{"type":"bogus","host":"x","port":1}`, "test-token")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST /proxy bogus type: got HTTP %d, want 400", rec.Code)
	}
	rec = doReq(t, srv, "POST", "/proxy", `{"type":"socks5","host":"127.0.0.1","port":1080,"username":"u","password":"s3cret"}`, "test-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /proxy: HTTP %d (%s)", rec.Code, rec.Body.String())
	}
	proxy = decode(t, rec)["proxy"].(map[string]any)
	if proxy["has_password"] != true || proxy["has_secret"] != false {
		t.Fatalf("proxy view flags wrong: %v", proxy)
	}
	if strings.Contains(rec.Body.String(), "s3cret") {
		t.Fatalf("proxy response must never contain the password")
	}
}

func TestEventsHandlerCursor(t *testing.T) {
	srv, sink, _ := testServer(t)
	for i := 1; i <= 3; i++ {
		if err := sink.Append(events.Event{Type: "new_message", ChatID: 1, MessageID: i, Text: "m"}); err != nil {
			t.Fatal(err)
		}
	}
	rec := doReq(t, srv, "GET", "/events?limit=10", "", "test-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /events: HTTP %d", rec.Code)
	}
	out := decode(t, rec)
	evs, ok := out["events"].([]any)
	if !ok || len(evs) != 3 {
		t.Fatalf("GET /events must return 3 events, got %v", out["events"])
	}
	if out["cursor"] != "1:3" {
		t.Fatalf("cursor must be the last event ID, got %v", out["cursor"])
	}
	rec = doReq(t, srv, "GET", "/events?after=1:1&limit=10", "", "test-token")
	out = decode(t, rec)
	evs, _ = out["events"].([]any)
	if len(evs) != 2 {
		t.Fatalf("GET /events?after=1:1 must return 2 events, got %d", len(evs))
	}
}

func TestAllowlistHandlers(t *testing.T) {
	srv, _, dir := testServer(t)
	// Empty by default (allow all).
	rec := doReq(t, srv, "GET", "/allowlist", "", "test-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /allowlist: HTTP %d", rec.Code)
	}
	chats := decode(t, rec)["allowlist"].(map[string]any)["chats"].([]any)
	if len(chats) != 0 {
		t.Fatalf("default allowlist must be empty, got %v", chats)
	}
	// Add two chats; a duplicate add is a no-op.
	rec = doReq(t, srv, "POST", "/allowlist/add", `{"chat":"8629398713"}`, "test-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /allowlist/add: HTTP %d (%s)", rec.Code, rec.Body.String())
	}
	rec = doReq(t, srv, "POST", "/allowlist/add", `{"chat":"@u7fb8653a"}`, "test-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /allowlist/add username: HTTP %d", rec.Code)
	}
	rec = doReq(t, srv, "POST", "/allowlist/add", `{"chat":"u7fb8653a"}`, "test-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /allowlist/add duplicate: HTTP %d", rec.Code)
	}
	chats = decode(t, rec)["allowlist"].(map[string]any)["chats"].([]any)
	if len(chats) != 2 {
		t.Fatalf("duplicate add must not grow the list, got %v", chats)
	}
	// The add was audited.
	auditData, err := os.ReadFile(filepath.Join(dir, "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(auditData), "allowlist-add") {
		t.Fatalf("audit log must record allowlist-add, got %s", auditData)
	}
	// Remove one; removing a missing chat is a no-op.
	rec = doReq(t, srv, "POST", "/allowlist/remove", `{"chat":"@u7fb8653a"}`, "test-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /allowlist/remove: HTTP %d", rec.Code)
	}
	chats = decode(t, rec)["allowlist"].(map[string]any)["chats"].([]any)
	if len(chats) != 1 || chats[0] != "8629398713" {
		t.Fatalf("after remove, list must be [8629398713], got %v", chats)
	}
	// Missing chat is a 400.
	rec = doReq(t, srv, "POST", "/allowlist/add", `{"chat":""}`, "test-token")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST /allowlist/add empty chat: got HTTP %d, want 400", rec.Code)
	}
	// Wrong method is a 405.
	rec = doReq(t, srv, "DELETE", "/allowlist", "", "test-token")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("DELETE /allowlist: got HTTP %d, want 405", rec.Code)
	}
}

func TestQueryInt(t *testing.T) {
	req := httptest.NewRequest("GET", "/x?limit=5", nil)
	if got := queryInt(req, "limit", 20); got != 5 {
		t.Errorf("queryInt limit=5: got %d", got)
	}
	req = httptest.NewRequest("GET", "/x", nil)
	if got := queryInt(req, "limit", 20); got != 20 {
		t.Errorf("queryInt missing: got %d, want default 20", got)
	}
	req = httptest.NewRequest("GET", "/x?limit=abc", nil)
	if got := queryInt(req, "limit", 20); got != 20 {
		t.Errorf("queryInt invalid: got %d, want default 20", got)
	}
	req = httptest.NewRequest("GET", "/x?limit=0", nil)
	if got := queryInt(req, "limit", 20); got != 20 {
		t.Errorf("queryInt zero: got %d, want default 20", got)
	}
}
