package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// The business handlers must reject wrong methods, missing auth and
// invalid bodies before touching the Telegram client (nil here).
func TestBusinessHandlerValidation(t *testing.T) {
	srv, _, _ := testServer(t)

	// Wrong method on GET and POST routes.
	if rec := doReq(t, srv, "POST", "/business", "{}", "test-token"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /business: got %d, want 405", rec.Code)
	}
	if rec := doReq(t, srv, "GET", "/business/hours", "", "test-token"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /business/hours: got %d, want 405", rec.Code)
	}
	if rec := doReq(t, srv, "GET", "/quick-replies/add", "", "test-token"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /quick-replies/add: got %d, want 405", rec.Code)
	}

	// Missing token.
	if rec := doReq(t, srv, "GET", "/business", "", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("GET /business without token: got %d, want 401", rec.Code)
	}

	// Invalid JSON body.
	if rec := doReq(t, srv, "POST", "/business/hours", "{nope", "test-token"); rec.Code != http.StatusBadRequest {
		t.Errorf("POST /business/hours bad JSON: got %d, want 400", rec.Code)
	}

	// Invalid hours spec is rejected before any Telegram call.
	if rec := doReq(t, srv, "POST", "/business/hours", `{"timezone_id":"Asia/Tehran","spec":"mon 99:00-10:00"}`, "test-token"); rec.Code != http.StatusBadRequest {
		t.Errorf("POST /business/hours bad spec: got %d, want 400", rec.Code)
	}

	// Missing required fields.
	for _, tc := range []struct{ path, body string }{
		{"/business/bots/connect", `{"rights":["reply"]}`},
		{"/business/bots/connect", `{"bot":"@x","rights":["fly"]}`},
		{"/business/bots/disconnect", `{}`},
		{"/business/bots/pause", `{"chat":"x"}`},
		{"/business/bots/disable-peer", `{}`},
		{"/business/bots/confirm", `{}`},
		{"/business/ads", `{}`},
		{"/business/folder-tags", `{}`},
		{"/business/emoji-status", `{}`},
		{"/quick-replies/send", `{"shortcut_id":1}`},
	} {
		if rec := doReq(t, srv, "POST", tc.path, tc.body, "test-token"); rec.Code != http.StatusBadRequest {
			t.Errorf("POST %s %s: got %d, want 400", tc.path, tc.body, rec.Code)
		}
	}

	// shortcut_id query parameter is required.
	if rec := doReq(t, srv, "GET", "/quick-replies/messages", "", "test-token"); rec.Code != http.StatusBadRequest {
		t.Errorf("GET /quick-replies/messages: got %d, want 400", rec.Code)
	}
}

func TestParseRightsJSON(t *testing.T) {
	r, err := parseRightsJSON(json.RawMessage(`["reply","transfer_stars"]`))
	if err != nil || !r.Reply || !r.TransferStars || r.EditName {
		t.Fatalf("array rights: %+v, %v", r, err)
	}
	r, err = parseRightsJSON(json.RawMessage(`"all"`))
	if err != nil || len(r.RightsList()) != 14 {
		t.Fatalf("all rights: %+v, %v", r, err)
	}
	r, err = parseRightsJSON(json.RawMessage(`{"reply":true,"edit_bio":true}`))
	if err != nil || !r.Reply || !r.EditBio {
		t.Fatalf("object rights: %+v, %v", r, err)
	}
	if _, err = parseRightsJSON(json.RawMessage(`["fly"]`)); err == nil {
		t.Fatal("unknown right must error")
	}
	if _, err = parseRightsJSON(json.RawMessage(`42`)); err == nil {
		t.Fatal("numeric rights must error")
	}
	if r, err = parseRightsJSON(nil); err != nil || len(r.RightsList()) != 0 {
		t.Fatalf("nil rights: %+v, %v", r, err)
	}
}

func TestRecipientsDefaults(t *testing.T) {
	rec := recipientsJSON{}.recipients()
	if !rec.ExistingChats || !rec.NewChats || !rec.Contacts || !rec.NonContacts {
		t.Fatalf("empty recipients must default to all chats: %+v", rec)
	}
	rec = recipientsJSON{Contacts: true, Users: []int64{1}}.recipients()
	if rec.ExistingChats || !rec.Contacts || len(rec.Users) != 1 {
		t.Fatalf("explicit recipients changed: %+v", rec)
	}
}
