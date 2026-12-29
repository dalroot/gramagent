package approvals

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "approvals.json")
	s, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	return s, path
}

func create(t *testing.T, s *Store) Request {
	t.Helper()
	r, err := s.Create(CreateParams{
		Title: "Open example.com", Details: "test",
		Chat: "@user", ChatID: 111, ApproverID: 111,
		Timeout: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMessage(r.ID, 42); err != nil {
		t.Fatal(err)
	}
	r.MessageID = 42
	return r
}

func TestParseDecision(t *testing.T) {
	for text, want := range map[string]struct {
		approved, ok bool
	}{
		"تأیید":        {true, true},
		"تایید":        {true, true},
		" approve ":    {true, true},
		"Approved.":    {true, true},
		"👍":            {true, true},
		"رد":           {false, true},
		"deny":         {false, true},
		"👎":            {false, true},
		"تأیید می‌کنم": {false, false},
		"maybe":        {false, false},
		"":             {false, false},
	} {
		approved, ok := ParseDecision(text)
		if approved != want.approved || ok != want.ok {
			t.Errorf("ParseDecision(%q) = %v,%v want %v,%v",
				text, approved, ok, want.approved, want.ok)
		}
	}
}

func TestHandleReplyOnlyApproverDecides(t *testing.T) {
	s, _ := testStore(t)
	r := create(t, s)

	// Wrong user, wrong message and non-decision text are all ignored.
	if _, ok := s.HandleReply(111, 42, 999, "تأیید"); ok {
		t.Fatal("a reply from another user must not decide")
	}
	if _, ok := s.HandleReply(111, 43, 111, "تأیید"); ok {
		t.Fatal("a reply to another message must not decide")
	}
	if _, ok := s.HandleReply(222, 42, 111, "تأیید"); ok {
		t.Fatal("a reply in another chat must not decide")
	}
	if _, ok := s.HandleReply(111, 42, 111, "سلام"); ok {
		t.Fatal("ordinary chat must not decide")
	}
	got, err := s.Get(r.ID)
	if err != nil || got.Status != StatusPending {
		t.Fatalf("request must stay pending, got %+v err %v", got, err)
	}

	decided, ok := s.HandleReply(111, 42, 111, "تأیید")
	if !ok || decided.Status != StatusApproved || decided.DecidedBy != 111 {
		t.Fatalf("approver reply must approve, got %+v ok=%v", decided, ok)
	}
	// A second decision cannot flip the first.
	if _, ok := s.HandleReply(111, 42, 111, "رد"); ok {
		t.Fatal("a decided request must not change")
	}
}

func TestHandleReplyDeny(t *testing.T) {
	s, _ := testStore(t)
	create(t, s)
	decided, ok := s.HandleReply(111, 42, 111, "deny")
	if !ok || decided.Status != StatusDenied {
		t.Fatalf("deny reply must deny, got %+v ok=%v", decided, ok)
	}
	if txt := decided.DecidedText(); txt == decided.Text {
		t.Fatal("decided text must add the outcome")
	}
}

func TestStorePersistsAndReloads(t *testing.T) {
	s, path := testStore(t)
	r := create(t, s)
	if _, ok := s.HandleReply(111, 42, 111, "approve"); !ok {
		t.Fatal("approve failed")
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("approvals file perm = %o, want 600", st.Mode().Perm())
	}
	reloaded, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reloaded.Get(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusApproved || got.MessageID != 42 || got.ApproverID != 111 {
		t.Fatalf("reloaded request wrong: %+v", got)
	}
}

func TestExpiry(t *testing.T) {
	s, _ := testStore(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	r := create(t, s)
	now = now.Add(2 * time.Minute)
	// A late approval expires instead of approving.
	decided, ok := s.HandleReply(111, 42, 111, "تأیید")
	if !ok || decided.Status != StatusExpired {
		t.Fatalf("late reply must expire, got %+v ok=%v", decided, ok)
	}
	got, _ := s.Get(r.ID)
	if got.Status != StatusExpired {
		t.Fatalf("status = %s, want expired", got.Status)
	}
}

func TestExpireDue(t *testing.T) {
	s, _ := testStore(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	create(t, s)
	if changed := s.ExpireDue(); len(changed) != 0 {
		t.Fatalf("nothing due yet, got %v", changed)
	}
	now = now.Add(2 * time.Minute)
	if changed := s.ExpireDue(); len(changed) != 1 || changed[0].Status != StatusExpired {
		t.Fatalf("one request must expire, got %v", changed)
	}
}

func TestWaitReturnsOnDecision(t *testing.T) {
	s, _ := testStore(t)
	r := create(t, s)
	go func() {
		time.Sleep(20 * time.Millisecond)
		s.HandleReply(111, 42, 111, "رد")
	}()
	got, err := s.Wait(context.Background(), r.ID, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusDenied {
		t.Fatalf("wait status = %s, want denied", got.Status)
	}
}

func TestWaitTimeoutStaysPending(t *testing.T) {
	s, _ := testStore(t)
	r := create(t, s)
	got, err := s.Wait(context.Background(), r.ID, 30*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusPending {
		t.Fatalf("wait timeout status = %s, want pending", got.Status)
	}
}

func TestCreateValidation(t *testing.T) {
	s, _ := testStore(t)
	if _, err := s.Create(CreateParams{Chat: "@u", ChatID: 1, ApproverID: 1}); err == nil {
		t.Fatal("missing title must fail")
	}
	if _, err := s.Create(CreateParams{Title: "x", Chat: "@u", ChatID: 1}); err == nil {
		t.Fatal("missing approver must fail")
	}
}
