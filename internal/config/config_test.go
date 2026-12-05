package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateAddr(t *testing.T) {
	cases := []struct {
		addr string
		want bool // true = accepted
	}{
		{"127.0.0.1:8089", true},
		{"127.0.0.1", true},
		{"[::1]:8089", true},
		{"[::1]", true},
		{"::1", true},
		{"localhost:8089", true},
		{"localhost", true},
		{"0.0.0.0:8089", false},
		{"192.168.1.5:8089", false},
		{"example.com:8089", false},
		{"[2001:db8::1]:8089", false},
		{"", false},
	}
	for _, tc := range cases {
		cfg := Config{APIAddr: tc.addr}
		err := cfg.ValidateAddr()
		if tc.want && err != nil {
			t.Errorf("ValidateAddr(%q): unexpected error: %v", tc.addr, err)
		}
		if !tc.want && err == nil {
			t.Errorf("ValidateAddr(%q): expected rejection, got none", tc.addr)
		}
	}
}

func TestProxyRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "proxy.json")

	// Missing file means none.
	p, err := LoadProxy(path)
	if err != nil {
		t.Fatalf("LoadProxy missing: %v", err)
	}
	if !p.IsNone() {
		t.Fatalf("missing proxy file must mean none, got %+v", p)
	}

	want := ProxyConfig{Type: ProxySOCKS5, Host: "127.0.0.1", Port: 1080, Username: "u", Password: "s3cret"}
	if err := SaveProxy(path, want); err != nil {
		t.Fatalf("SaveProxy: %v", err)
	}
	if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("proxy file must be 0600, got %v / %v", st, err)
	}
	got, err := LoadProxy(path)
	if err != nil {
		t.Fatalf("LoadProxy: %v", err)
	}
	if got != want {
		t.Fatalf("round-trip mismatch: got %+v, want %+v", got, want)
	}
	// Secrets are never in the public view.
	if got.View().HasPassword != true || got.View().HasSecret != false {
		t.Fatalf("view flags wrong: %+v", got.View())
	}

	// Invalid settings are rejected on save.
	if err := SaveProxy(path, ProxyConfig{Type: "bogus", Host: "x", Port: 1}); err == nil {
		t.Fatalf("SaveProxy must reject an unknown proxy type")
	}
	if err := SaveProxy(path, ProxyConfig{Type: ProxyMTProto, Host: "x", Port: 1, Secret: "zz"}); err == nil {
		t.Fatalf("SaveProxy must reject an invalid MTProto secret")
	}
}

func TestAutoReadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "auto-read.json")

	// Missing file means ON (the default).
	enabled, err := LoadAutoRead(path)
	if err != nil || !enabled {
		t.Fatalf("missing auto-read file must mean on, got %v / %v", enabled, err)
	}
	if err := SaveAutoRead(path, false); err != nil {
		t.Fatalf("SaveAutoRead: %v", err)
	}
	if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("auto-read file must be 0600, got %v / %v", st, err)
	}
	enabled, err = LoadAutoRead(path)
	if err != nil || enabled {
		t.Fatalf("saved off must load as off, got %v / %v", enabled, err)
	}
	if err := SaveAutoRead(path, true); err != nil {
		t.Fatalf("SaveAutoRead on: %v", err)
	}
	enabled, err = LoadAutoRead(path)
	if err != nil || !enabled {
		t.Fatalf("saved on must load as on, got %v / %v", enabled, err)
	}
}

func TestAppCredentialsEnvPrecedence(t *testing.T) {
	// Environment wins over .env; .env wins over the built-in default.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"),
		[]byte("GRAMAGENT_APP_ID=111\nGRAMAGENT_APP_HASH=from-dotenv\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GRAMAGENT_CONFIG_DIR", dir)
	t.Setenv("GRAMAGENT_DATA_DIR", dir)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.AppID != 111 || cfg.AppHash != "from-dotenv" {
		t.Fatalf("dotenv must win over built-in default, got id=%d hash=%q", cfg.AppID, cfg.AppHash)
	}

	t.Setenv("GRAMAGENT_APP_ID", "222")
	t.Setenv("GRAMAGENT_APP_HASH", "from-env")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load with env: %v", err)
	}
	if cfg.AppID != 222 || cfg.AppHash != "from-env" {
		t.Fatalf("env must win over .env, got id=%d hash=%q", cfg.AppID, cfg.AppHash)
	}

	// Neither env nor .env: the built-in GramAgent app credentials.
	dir2 := t.TempDir()
	t.Setenv("GRAMAGENT_CONFIG_DIR", dir2)
	t.Setenv("GRAMAGENT_DATA_DIR", dir2)
	t.Setenv("GRAMAGENT_APP_ID", "")
	t.Setenv("GRAMAGENT_APP_HASH", "")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load default: %v", err)
	}
	if cfg.AppID != DefaultAppID || cfg.AppHash != DefaultAppHash {
		t.Fatalf("default must be the built-in app credentials, got id=%d", cfg.AppID)
	}
}

func TestLoadCreatesDirsAndToken(t *testing.T) {
	dir := t.TempDir()
	cfgDir := filepath.Join(dir, "cfg")
	dataDir := filepath.Join(dir, "data")
	t.Setenv("GRAMAGENT_CONFIG_DIR", cfgDir)
	t.Setenv("GRAMAGENT_DATA_DIR", dataDir)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if st, err := os.Stat(cfgDir); err != nil || !st.IsDir() {
		t.Fatalf("config dir must be created: %v", err)
	}
	if cfg.APIToken == "" {
		t.Fatalf("API token must be generated on first run")
	}
	if st, err := os.Stat(filepath.Join(cfgDir, ".env")); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf(".env must be 0600, got %v / %v", st, err)
	}
	// Second load reuses the stored token.
	cfg2, err := Load()
	if err != nil {
		t.Fatalf("Load again: %v", err)
	}
	if cfg2.APIToken != cfg.APIToken {
		t.Fatalf("API token must persist across loads")
	}
}
