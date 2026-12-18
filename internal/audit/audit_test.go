package audit

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLogAppendsJSONL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "audit.jsonl")

	if err := Log(path, Entry{Action: "send", Chat: "123", Result: "ok"}); err != nil {
		t.Fatal(err)
	}
	if err := Log(path, Entry{Action: "send-photo", Chat: "123", Result: "error: boom", Detail: "/tmp/x.jpg"}); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(path); err != nil {
		t.Fatal(err)
	} else if st.Mode().Perm() != 0o600 {
		t.Fatalf("audit file mode = %o, want 0600", st.Mode().Perm())
	}

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var entries []Entry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e Entry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			t.Fatalf("line is not valid JSON: %v", err)
		}
		entries = append(entries, e)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("got %d entries, want 2", len(entries))
	}
	if entries[0].Action != "send" || entries[0].Result != "ok" {
		t.Fatalf("first entry mismatch: %+v", entries[0])
	}
	if entries[1].Action != "send-photo" || entries[1].Result != "error: boom" || entries[1].Detail != "/tmp/x.jpg" {
		t.Fatalf("second entry mismatch: %+v", entries[1])
	}
	if entries[0].Time.IsZero() {
		t.Fatal("timestamp was not filled in")
	}
}
