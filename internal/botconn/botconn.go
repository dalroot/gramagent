// Package botconn is AgentGram's full Telegram bot connector.
//
// It gives an agent its own bot as its full control panel in
// Telegram — not approval-only:
//
//   - Setup, with an approval card at every sensitive step. The user
//     either connects an existing bot (token in a secure file or the
//     environment, verified with getMe) or lets AgentGram create one
//     through @BotFather. The agent proposes a name and username; the
//     user may suggest their own instead, and nothing is created or
//     connected before the user's explicit approval card.
//   - Approval cards. Before a bot exists the card goes from the
//     AgentGram account and the user decides by replying «تأیید»/«رد»
//     to it. Once the bot is connected the card arrives in the bot
//     with glass (inline) buttons, and the message is edited in place
//     after the click: buttons removed, «✅ تأیید شد»/«❌ رد شد» added.
//   - A bot runtime that long-polls updates (message + callback_query)
//     and serves the panel: two-way real-time chat and media, a command
//     menu (/start /status /tasks /approvals /settings /help) with
//     glass buttons edited in place, tasks the owner pauses/resumes/
//     cancels, result notifications, and in-bot settings. Only the
//     owner (bound by owner_chat_id or a one-time pairing code) is
//     served; everyone else gets no reply and no event. Owner actions
//     queue as panel events for the agent's long-poll.
//
// The bot token lives only in a 0600 token file. It is never printed,
// logged, returned by the API, or stored in the settings file.
//
// This is AgentGram's own approval flow. It does not replace another
// app's built-in approval card (for example Muse's system card): such
// a card can only be decided inside that app, unless that app itself
// connects to this API and treats the Telegram decision as its own.
package botconn

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Settings is the connected bot's identity and owner binding. It never
// holds the token; TokenFile points at the 0600 file that does.
type Settings struct {
	Username    string `json:"username,omitempty"`
	BotID       int64  `json:"bot_id,omitempty"`
	OwnerChatID int64  `json:"owner_chat_id,omitempty"`
	TokenFile   string `json:"token_file,omitempty"`
	Connected   bool   `json:"connected"`
	// Paired is true once the owner is bound, either by an explicit
	// owner_chat_id at setup or by sending the one-time pairing code
	// in the bot. Until then only the pairing code is accepted.
	Paired bool `json:"paired,omitempty"`
	// PairingCodeHash is the SHA-256 of the one-time pairing code;
	// the code itself is shown once at setup and never stored.
	PairingCodeHash string    `json:"pairing_code_hash,omitempty"`
	PairingExpires  time.Time `json:"pairing_expires,omitempty"`
	UpdatedAt       time.Time `json:"updated_at,omitempty"`
}

// Status is the public view of the connector. It never contains the
// token or its file contents.
type Status struct {
	Connected   bool   `json:"connected"`
	Username    string `json:"username,omitempty"`
	BotID       int64  `json:"bot_id,omitempty"`
	OwnerChatID int64  `json:"owner_chat_id,omitempty"`
	Running     bool   `json:"running"`
	Paired      bool   `json:"paired"`
	// PairingCode is the one-time code to send in the bot, present
	// only in the setup response while pairing is pending. It is
	// held in memory only and never persisted or logged.
	PairingCode string `json:"pairing_code,omitempty"`
}

// SettingsStore persists Settings in a JSON file (0600).
type SettingsStore struct {
	mu   sync.Mutex
	path string
	cur  Settings
}

// NewSettingsStore opens (or creates) the settings file at path.
func NewSettingsStore(path string) (*SettingsStore, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	s := &SettingsStore{path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, fmt.Errorf("read bot settings: %w", err)
	}
	if len(data) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(data, &s.cur); err != nil {
		return nil, fmt.Errorf("parse bot settings: %w", err)
	}
	return s, nil
}

// Path is the settings file path; panel state lives beside it.
func (s *SettingsStore) Path() string { return s.path }

// Get returns the current settings.
func (s *SettingsStore) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cur
}

// Save replaces the settings atomically with 0600 permissions.
func (s *SettingsStore) Save(next Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next.UpdatedAt = time.Now().UTC()
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write bot settings: %w", err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("replace bot settings: %w", err)
	}
	if err := os.Chmod(s.path, 0o600); err != nil {
		return err
	}
	s.cur = next
	return nil
}

// tokenPattern matches a Telegram bot token. It is used to parse and
// validate tokens, never to log them.
var tokenPattern = regexp.MustCompile(`\b\d{6,}:[A-Za-z0-9_-]{20,}\b`)

// ParseToken extracts a bot token from free text (a BotFather reply or
// a token file). It returns "" when there is none.
func ParseToken(text string) string {
	return tokenPattern.FindString(text)
}

// ReadTokenFile reads a bot token from a secure file. The file may
// hold the raw token or a KEY=value line. The value is never logged.
func ReadTokenFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read bot token file: %w", err)
	}
	tok := ParseToken(string(data))
	if tok == "" {
		return "", fmt.Errorf("no bot token found in %s", path)
	}
	return tok, nil
}

// SaveToken writes the bot token to path with 0600 permissions.
func SaveToken(path, token string) error {
	if ParseToken(token) != token {
		return fmt.Errorf("invalid bot token")
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte("GRAMAGENT_BOT_TOKEN="+token+"\n"), 0o600); err != nil {
		return fmt.Errorf("write bot token file: %w", err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace bot token file: %w", err)
	}
	return os.Chmod(path, 0o600)
}

// TokenFromEnv returns the bot token from GRAMAGENT_BOT_TOKEN, or "".
func TokenFromEnv() string {
	return ParseToken(os.Getenv("GRAMAGENT_BOT_TOKEN"))
}

// usernamePattern is Telegram's bot username rule: 5-32 chars of
// letters, digits and underscores, ending in "bot" (any case).
var usernamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{1,28}[Bb][Oo][Tt]$`)

// ValidBotUsername reports whether username can be a bot username.
func ValidBotUsername(username string) bool {
	u := strings.TrimPrefix(strings.TrimSpace(username), "@")
	return len(u) >= 5 && len(u) <= 32 && usernamePattern.MatchString(u)
}

// SuggestUsername proposes a bot username from the agent's name, for
// the user to accept or replace with their own suggestion.
func SuggestUsername(agentName string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(agentName) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteByte('_')
		}
	}
	base := strings.Trim(b.String(), "_")
	if base == "" {
		base = "agent"
	}
	if base[0] >= '0' && base[0] <= '9' {
		base = "a" + base
	}
	if !strings.HasSuffix(base, "bot") {
		base += "_bot"
	}
	if len(base) > 32 {
		base = strings.TrimRight(base[:28], "_") + "_bot"
	}
	return base
}
