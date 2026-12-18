// Proxy configuration: the user-chosen Telegram proxy, like the proxy
// settings in Telegram Desktop (SOCKS5, HTTP, MTProto).
//
// The setting is stored as JSON (0600) in the config directory
// (tdata/proxy.json when portable, else ~/.config/gramagent/proxy.json).
// It is never committed to the repo. Secrets (password, MTProto secret)
// are stored only in that file and are never printed: show/GET outputs
// carry only has_password / has_secret flags.
//
// This is the USER proxy. It sits on top of the environment egress
// proxy (GRAMAGENT_PROXY / ALL_PROXY): traffic goes
// user-proxy -> egress-proxy -> Telegram, or user-proxy -> Telegram
// when the egress proxy is absent. With type "none" the behavior is
// exactly the old one: egress proxy only (or direct dial).
package config

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gotd/td/mtproxy"
)

// ProxyType is one of the proxy kinds Telegram clients support.
type ProxyType string

const (
	ProxyNone    ProxyType = "none"
	ProxySOCKS5  ProxyType = "socks5"
	ProxyHTTP    ProxyType = "http"
	ProxyMTProto ProxyType = "mtproto"
)

// ProxyConfig is the persisted user proxy setting.
type ProxyConfig struct {
	Type     ProxyType `json:"type"`
	Host     string    `json:"host,omitempty"`
	Port     int       `json:"port,omitempty"`
	Username string    `json:"username,omitempty"`
	// Password is the SOCKS5/HTTP proxy password. Never printed.
	Password string `json:"password,omitempty"`
	// Secret is the MTProto proxy secret as a hex string (32 hex chars
	// for a simple secret, dd-prefixed for secured, ee-prefixed + host
	// for TLS). Never printed.
	Secret string `json:"secret,omitempty"`
}

// ProxyView is the safe public shape of a proxy setting: no secrets.
type ProxyView struct {
	Type        ProxyType `json:"type"`
	Host        string    `json:"host,omitempty"`
	Port        int       `json:"port,omitempty"`
	Username    string    `json:"username,omitempty"`
	HasPassword bool      `json:"has_password"`
	HasSecret   bool      `json:"has_secret"`
}

// View returns the safe public shape of the setting.
func (p ProxyConfig) View() ProxyView {
	return ProxyView{
		Type:        p.Type,
		Host:        p.Host,
		Port:        p.Port,
		Username:    p.Username,
		HasPassword: p.Password != "",
		HasSecret:   p.Secret != "",
	}
}

// Addr returns "host:port".
func (p ProxyConfig) Addr() string {
	return net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
}

// IsNone reports whether no user proxy is configured.
func (p ProxyConfig) IsNone() bool {
	return p.Type == "" || p.Type == ProxyNone
}

// Validate checks the setting. A bad secret or missing host/port is
// rejected here so a broken proxy can never be saved.
func (p ProxyConfig) Validate() error {
	switch p.Type {
	case "", ProxyNone:
		return nil
	case ProxySOCKS5, ProxyHTTP, ProxyMTProto:
	default:
		return fmt.Errorf("unknown proxy type %q (want none, socks5, http or mtproto)", p.Type)
	}
	if strings.TrimSpace(p.Host) == "" {
		return fmt.Errorf("proxy host is required for type %q", p.Type)
	}
	if p.Port < 1 || p.Port > 65535 {
		return fmt.Errorf("proxy port %d is out of range (1-65535)", p.Port)
	}
	if p.Type == ProxyMTProto {
		if _, err := DecodeMTProtoSecret(p.Secret); err != nil {
			return fmt.Errorf("invalid mtproto secret: %w", err)
		}
	}
	return nil
}

// DecodeMTProtoSecret hex-decodes an MTProto proxy secret and checks it
// with gotd's parser (simple 16-byte, dd-secured, ee-TLS forms).
func DecodeMTProtoSecret(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("secret is empty")
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("secret is not valid hex: %w", err)
	}
	if _, err := mtproxy.ParseSecret(b); err != nil {
		return nil, err
	}
	return b, nil
}

// LoadProxy reads the persisted proxy setting. A missing file means
// "none". GRAMAGENT_PROXY_TYPE (with GRAMAGENT_PROXY_HOST,
// GRAMAGENT_PROXY_PORT, GRAMAGENT_PROXY_USER, GRAMAGENT_PROXY_PASS,
// GRAMAGENT_PROXY_SECRET) overrides the file when set.
func LoadProxy(path string) (ProxyConfig, error) {
	if t := strings.TrimSpace(os.Getenv("GRAMAGENT_PROXY_TYPE")); t != "" {
		p := ProxyConfig{
			Type:     ProxyType(strings.ToLower(t)),
			Host:     strings.TrimSpace(os.Getenv("GRAMAGENT_PROXY_HOST")),
			Port:     0,
			Username: os.Getenv("GRAMAGENT_PROXY_USER"),
			Password: os.Getenv("GRAMAGENT_PROXY_PASS"),
			Secret:   strings.TrimSpace(os.Getenv("GRAMAGENT_PROXY_SECRET")),
		}
		if v := strings.TrimSpace(os.Getenv("GRAMAGENT_PROXY_PORT")); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return p, fmt.Errorf("GRAMAGENT_PROXY_PORT must be a number: %w", err)
			}
			p.Port = n
		}
		if err := p.Validate(); err != nil {
			return p, err
		}
		return p, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ProxyConfig{Type: ProxyNone}, nil
		}
		return ProxyConfig{}, err
	}
	var p ProxyConfig
	if err := json.Unmarshal(data, &p); err != nil {
		return ProxyConfig{}, fmt.Errorf("invalid proxy config %s: %w", path, err)
	}
	if p.Type == "" {
		p.Type = ProxyNone
	}
	if err := p.Validate(); err != nil {
		return p, fmt.Errorf("proxy config %s: %w", path, err)
	}
	return p, nil
}

// SaveProxy validates and persists the proxy setting (0600).
func SaveProxy(path string, p ProxyConfig) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}
