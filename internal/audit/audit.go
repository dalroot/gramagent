// Package audit is the append-only log of mutating actions.
//
// Every action that changes Telegram state or GramAgent settings is
// recorded as one JSON line in audit.jsonl (0600) in the config
// directory: timestamp, action, chat, result. The log is local only
// and is never committed to the repo. Logging is best effort: a
// failed write never fails the action it records.
package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Entry is one audited action.
type Entry struct {
	Time   time.Time `json:"time"`
	Action string    `json:"action"`
	Chat   string    `json:"chat,omitempty"`
	Result string    `json:"result"` // "ok" or "error: <message>"
	Detail string    `json:"detail,omitempty"`
}

// Log appends one entry to the audit file (0600), creating parent
// directories (0700) as needed.
func Log(path string, e Entry) error {
	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open audit file: %w", err)
	}
	defer f.Close()
	if _, err := f.Write(append(data, '\n')); err != nil {
		return err
	}
	return nil
}
