// Chat allowlist: which chats the daemon and CLI may read from or
// send to, as a safety rail on the local API.
//
// The list is stored as JSON (0600) in the config directory
// (tdata/allowlist.json when portable, else
// ~/.config/gramagent/allowlist.json). It is never committed to the
// repo. Entries are numeric chat IDs or usernames (with or without @,
// with or without a t.me/ prefix). An empty or missing list means
// "allow all" (backward compatible): the allowlist only restricts
// once it has at least one entry.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Allowlist is the persisted chat allowlist.
type Allowlist struct {
	Chats []string `json:"chats"`
}

// LoadAllowlist reads the persisted allowlist. A missing file means
// "allow all" (empty list).
func LoadAllowlist(path string) (Allowlist, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Allowlist{}, nil
		}
		return Allowlist{}, err
	}
	var l Allowlist
	if err := json.Unmarshal(data, &l); err != nil {
		return Allowlist{}, fmt.Errorf("invalid allowlist %s: %w", path, err)
	}
	return l, nil
}

// SaveAllowlist validates and persists the allowlist (0600).
func SaveAllowlist(path string, l Allowlist) error {
	for _, c := range l.Chats {
		if strings.TrimSpace(c) == "" {
			return fmt.Errorf("allowlist entries must not be empty")
		}
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

// Empty reports whether the list allows everything.
func (l Allowlist) Empty() bool {
	return len(l.Chats) == 0
}

// Allows reports whether a chat is allowed. id is the chat's numeric
// ID (0 when unknown) and target is the chat as the user typed it
// (username, phone, link or numeric ID). An empty list allows all.
func (l Allowlist) Allows(id int64, target string) bool {
	if l.Empty() {
		return true
	}
	norm := NormalizeChatRef(target)
	for _, entry := range l.Chats {
		if n, err := strconv.ParseInt(strings.TrimSpace(entry), 10, 64); err == nil {
			if id != 0 && n == id {
				return true
			}
			continue
		}
		if NormalizeChatRef(entry) == norm && norm != "" {
			return true
		}
	}
	return false
}

// NormalizeChatRef strips @ and t.me/ prefixes and lower-cases a chat
// reference for comparison.
func NormalizeChatRef(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "@")
	s = strings.TrimPrefix(s, "https://t.me/")
	s = strings.TrimPrefix(s, "http://t.me/")
	s = strings.TrimPrefix(s, "t.me/")
	return strings.ToLower(s)
}
