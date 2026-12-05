// Auto-read setting: whether the daemon marks every new incoming
// message as read, like a human client opening the chat.
//
// The flag is stored as JSON (0600) in the config directory
// (tdata/auto-read.json when portable, else
// ~/.config/gramagent/auto-read.json). It is never committed to the
// repo. A missing file means ON: auto-read is the default, and the
// daemon re-reads the file on every new message, so flipping the flag
// via the CLI or API takes effect immediately with no restart.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type autoReadFile struct {
	Enabled bool `json:"enabled"`
}

// LoadAutoRead reads the persisted auto-read flag. A missing file
// means ON. GRAMAGENT_AUTO_READ overrides the file when set.
func LoadAutoRead(path string) (bool, error) {
	if v := strings.TrimSpace(os.Getenv("GRAMAGENT_AUTO_READ")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return true, fmt.Errorf("GRAMAGENT_AUTO_READ must be true or false: %w", err)
		}
		return b, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return true, nil
		}
		return true, err
	}
	var f autoReadFile
	if err := json.Unmarshal(data, &f); err != nil {
		return true, fmt.Errorf("invalid auto-read config %s: %w", path, err)
	}
	return f.Enabled, nil
}

// SaveAutoRead persists the auto-read flag (0600).
func SaveAutoRead(path string, enabled bool) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(autoReadFile{Enabled: enabled}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}
