package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAllowlistRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "allowlist.json")

	// Missing file means allow all.
	l, err := LoadAllowlist(path)
	if err != nil {
		t.Fatal(err)
	}
	if !l.Empty() {
		t.Fatalf("missing file should give an empty allowlist, got %+v", l)
	}
	if !l.Allows(123, "@someone") {
		t.Fatal("empty allowlist must allow everything")
	}

	// Save and reload.
	l = Allowlist{Chats: []string{"8629398713", "@u7fb8653a"}}
	if err := SaveAllowlist(path, l); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(path); err != nil {
		t.Fatal(err)
	} else if st.Mode().Perm() != 0o600 {
		t.Fatalf("allowlist file mode = %o, want 0600", st.Mode().Perm())
	}
	l2, err := LoadAllowlist(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(l2.Chats) != 2 || l2.Chats[0] != "8629398713" || l2.Chats[1] != "@u7fb8653a" {
		t.Fatalf("round-trip mismatch: %+v", l2)
	}
}

func TestAllowlistAllows(t *testing.T) {
	l := Allowlist{Chats: []string{"8629398713", "@u7fb8653a", "777000"}}
	cases := []struct {
		id     int64
		target string
		want   bool
	}{
		{8629398713, "8629398713", true},    // numeric ID match
		{8629398713, "@J4MASB", true},       // same chat by username (ID matches)
		{0, "@u7fb8653a", true},             // username match, unknown ID
		{0, "u7fb8653a", true},              // @ optional
		{0, "https://t.me/u7fb8653a", true}, // t.me link
		{777000, "777000", true},
		{12345, "12345", false}, // not listed
		{0, "@someoneelse", false},
		{0, "", false},
	}
	for _, tc := range cases {
		if got := l.Allows(tc.id, tc.target); got != tc.want {
			t.Errorf("Allows(%d, %q) = %v, want %v", tc.id, tc.target, got, tc.want)
		}
	}
}

func TestNormalizeChatRef(t *testing.T) {
	cases := map[string]string{
		"@User":             "user",
		"https://t.me/User": "user",
		"http://t.me/User":  "user",
		"t.me/User":         "user",
		"  @User  ":         "user",
		"8629398713":        "8629398713",
	}
	for in, want := range cases {
		if got := NormalizeChatRef(in); got != want {
			t.Errorf("NormalizeChatRef(%q) = %q, want %q", in, got, want)
		}
	}
}
