// Package config loads GramAgent configuration.
//
// Configuration comes from environment variables, with an optional .env
// file in the config directory as a fallback. Secrets (api_hash, API token)
// are never printed or logged by this package.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config holds all GramAgent runtime configuration.
type Config struct {
	// AppID and AppHash identify the GramAgent application to Telegram.
	// They default to the GramAgent app's own credentials (registered at
	// https://my.telegram.org for this project), so users can log in
	// with just a phone number + code, like Telegram Desktop. Set
	// GRAMAGENT_APP_ID / GRAMAGENT_APP_HASH to use your own app instead.
	AppID   int
	AppHash string

	// SessionPath is where the MTProto session is stored (0600).
	SessionPath string
	// APIAddr is the local HTTP API listen address. It must be a loopback
	// address; anything else is rejected.
	APIAddr string
	// APIToken is the Bearer token for the local HTTP API.
	APIToken string
	// TokenPath is the file the API token is stored in (.env, 0600).
	TokenPath string
	// ProxyPath is the file the user proxy setting is stored in
	// (proxy.json, 0600). Never committed to the repo.
	ProxyPath string
	// AutoReadPath is the file the auto-read flag is stored in
	// (auto-read.json, 0600). Never committed to the repo.
	AutoReadPath string
	// AllowlistPath is the file the chat allowlist is stored in
	// (allowlist.json, 0600). Never committed to the repo.
	AllowlistPath string
	// AuditPath is the append-only audit log (audit.jsonl, 0600).
	// Never committed to the repo.
	AuditPath string
	// PhotoDirs are the directories local files for /send-photo,
	// /send-video and profile photos must live under. From
	// GRAMAGENT_PHOTO_DIRS (comma-separated); default ~/workspace
	// and /tmp.
	PhotoDirs []string
	// SessionPassphrase, from GRAMAGENT_SESSION_PASSPHRASE, encrypts
	// the session file at rest when set. Empty means the session is
	// stored as plain text (0600), as before. Never printed or logged.
	SessionPassphrase string
	// EventsPath is the JSONL file new-message events are appended to.
	EventsPath string
	// ApprovalsPath is the JSON file approval requests are stored in
	// (approvals.json, 0600) in the data directory.
	ApprovalsPath string
	// BotSettingsPath is the connected-bot settings file (bot.json,
	// 0600) in the data directory. It never holds the bot token.
	BotSettingsPath string
	// BotTokenPath is the bot token file (bot-token.env, 0600) in
	// the config directory. The token is never printed or logged.
	BotTokenPath string
	// ConfigDir holds session + .env. DataDir holds events.
	ConfigDir string
	DataDir   string
}

// portableDir returns the tdata directory next to the executable if it
// exists, like Telegram Desktop portable: all GramAgent state (session,
// .env, events) lives in tdata next to the program, so the whole setup
// can be moved or copied as one folder. Empty when not portable.
func portableDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Join(filepath.Dir(exe), "tdata")
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		return dir
	}
	return ""
}

// DefaultConfigDir returns ~/.config/gramagent, or the tdata directory
// next to the executable when running portable.
func DefaultConfigDir() (string, error) {
	if p := portableDir(); p != "" {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "gramagent"), nil
}

// DefaultDataDir returns ~/.local/share/gramagent, or the tdata
// directory next to the executable when running portable.
func DefaultDataDir() (string, error) {
	if p := portableDir(); p != "" {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "gramagent"), nil
}

// DefaultAppID and DefaultAppHash are the GramAgent application's own
// Telegram API credentials, registered at https://my.telegram.org for
// the GramAgent app. Like Telegram Desktop, which ships with its own
// credentials baked in, GramAgent uses these by default; they identify
// the application, not any user account. Override with
// GRAMAGENT_APP_ID / GRAMAGENT_APP_HASH to use your own app.
const (
	DefaultAppID   = 36519791
	DefaultAppHash = "86fc2a652476a514d2b8c46112cfb649"
)

// Load reads configuration from the environment and the .env file.
// It creates the config/data directories and generates an API token on
// first run. It never fails when Telegram credentials are absent; call
// Configured to check whether they are present.
func Load() (Config, error) {
	var cfg Config

	if dir := os.Getenv("GRAMAGENT_CONFIG_DIR"); dir != "" {
		cfg.ConfigDir = dir
	} else {
		dir, err := DefaultConfigDir()
		if err != nil {
			return cfg, fmt.Errorf("config dir: %w", err)
		}
		cfg.ConfigDir = dir
	}
	if dir := os.Getenv("GRAMAGENT_DATA_DIR"); dir != "" {
		cfg.DataDir = dir
	} else {
		dir, err := DefaultDataDir()
		if err != nil {
			return cfg, fmt.Errorf("data dir: %w", err)
		}
		cfg.DataDir = dir
	}
	if err := os.MkdirAll(cfg.ConfigDir, 0o700); err != nil {
		return cfg, fmt.Errorf("create config dir: %w", err)
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return cfg, fmt.Errorf("create data dir: %w", err)
	}

	// .env file in the config dir is the fallback source. Environment
	// variables always win over .env values.
	envFile := readDotEnv(filepath.Join(cfg.ConfigDir, ".env"))
	get := func(key string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return envFile[key]
	}

	if v := get("GRAMAGENT_APP_ID"); v != "" {
		id, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return cfg, fmt.Errorf("GRAMAGENT_APP_ID must be a number: %w", err)
		}
		cfg.AppID = id
	} else {
		cfg.AppID = DefaultAppID
	}
	cfg.AppHash = get("GRAMAGENT_APP_HASH")
	if cfg.AppHash == "" {
		cfg.AppHash = DefaultAppHash
	}

	if v := os.Getenv("GRAMAGENT_SESSION"); v != "" {
		cfg.SessionPath = v
	} else {
		cfg.SessionPath = filepath.Join(cfg.ConfigDir, "session")
	}

	cfg.APIAddr = get("GRAMAGENT_API_ADDR")
	if cfg.APIAddr == "" {
		cfg.APIAddr = "127.0.0.1:8089"
	}

	cfg.TokenPath = filepath.Join(cfg.ConfigDir, ".env")
	cfg.ProxyPath = filepath.Join(cfg.ConfigDir, "proxy.json")
	cfg.AutoReadPath = filepath.Join(cfg.ConfigDir, "auto-read.json")
	cfg.AllowlistPath = filepath.Join(cfg.ConfigDir, "allowlist.json")
	cfg.AuditPath = filepath.Join(cfg.ConfigDir, "audit.jsonl")
	cfg.SessionPassphrase = os.Getenv("GRAMAGENT_SESSION_PASSPHRASE")

	if v := strings.TrimSpace(os.Getenv("GRAMAGENT_PHOTO_DIRS")); v != "" {
		for _, d := range strings.Split(v, ",") {
			if d = strings.TrimSpace(d); d != "" {
				cfg.PhotoDirs = append(cfg.PhotoDirs, d)
			}
		}
	}
	if len(cfg.PhotoDirs) == 0 {
		home, _ := os.UserHomeDir()
		if home != "" {
			cfg.PhotoDirs = append(cfg.PhotoDirs, filepath.Join(home, "workspace"))
		}
		cfg.PhotoDirs = append(cfg.PhotoDirs, os.TempDir())
	}
	cfg.APIToken = get("GRAMAGENT_API_TOKEN")
	if cfg.APIToken == "" {
		token, err := generateToken()
		if err != nil {
			return cfg, fmt.Errorf("generate API token: %w", err)
		}
		cfg.APIToken = token
		if err := writeDotEnvValue(cfg.TokenPath, "GRAMAGENT_API_TOKEN", token); err != nil {
			return cfg, fmt.Errorf("store API token: %w", err)
		}
	}

	cfg.EventsPath = filepath.Join(cfg.DataDir, "events.jsonl")
	cfg.ApprovalsPath = filepath.Join(cfg.DataDir, "approvals.json")
	cfg.BotSettingsPath = filepath.Join(cfg.DataDir, "bot.json")
	cfg.BotTokenPath = filepath.Join(cfg.ConfigDir, "bot-token.env")
	return cfg, nil
}

// Configured reports whether Telegram API credentials are present.
func (c Config) Configured() bool {
	return c.AppID != 0 && c.AppHash != ""
}

// ValidateAddr rejects non-loopback API listen addresses.
func (c Config) ValidateAddr() error {
	host := c.APIAddr
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	} else {
		// No port (e.g. "127.0.0.1" or "[::1]"): the whole value is
		// the host. net.SplitHostPort rejects a bare IPv6 address
		// without brackets too, so trim them if present.
		host = strings.Trim(host, "[]")
	}
	switch host {
	case "127.0.0.1", "::1", "localhost":
		return nil
	default:
		return fmt.Errorf("API address %q is not loopback; refusing to listen on a non-local address", c.APIAddr)
	}
}

// readDotEnv parses a simple KEY=VALUE file. Missing file is not an error.
func readDotEnv(path string) map[string]string {
	out := map[string]string{}
	data, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		v = strings.Trim(v, `"'`)
		if k != "" {
			out[k] = v
		}
	}
	return out
}

// writeDotEnvValue sets one KEY=VALUE pair in a .env file (0600),
// preserving the other lines.
func writeDotEnvValue(path, key, value string) error {
	existing := readDotEnv(path)
	existing[key] = value

	var b strings.Builder
	for k, v := range existing {
		fmt.Fprintf(&b, "%s=%s\n", k, v)
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
}

// generateToken returns a random 32-byte hex token.
func generateToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
