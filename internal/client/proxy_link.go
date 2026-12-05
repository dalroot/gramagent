package client

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/dalroot/gramagent/internal/config"
)

// ParseProxyLink parses a Telegram proxy share link into a proxy
// setting. Accepted forms:
//
//	t.me/proxy?server=HOST&port=PORT&secret=SECRET   (MTProto)
//	t.me/socks?server=HOST&port=PORT&user=U&pass=P   (SOCKS5)
//	tg://proxy?server=...&port=...&secret=...
//	tg://socks?server=...&port=...&user=...&pass=...
//
// telegram.me is accepted as a host alias for t.me. The secret is a
// hex string (simple 32 hex chars, dd-prefixed secured, ee-prefixed
// TLS). The returned setting is validated; invalid links are rejected.
func ParseProxyLink(link string) (config.ProxyConfig, error) {
	link = strings.TrimSpace(link)
	if link == "" {
		return config.ProxyConfig{}, fmt.Errorf("empty proxy link")
	}
	u, err := url.Parse(link)
	if err != nil {
		return config.ProxyConfig{}, fmt.Errorf("invalid proxy link: %w", err)
	}
	var kind string
	switch strings.ToLower(u.Scheme) {
	case "https", "http":
		host := strings.ToLower(u.Host)
		if host != "t.me" && host != "telegram.me" {
			return config.ProxyConfig{}, fmt.Errorf("unsupported proxy link host %q (want t.me)", u.Host)
		}
		kind = strings.ToLower(strings.Trim(strings.TrimSuffix(u.Path, "/"), "/"))
	case "tg":
		kind = strings.ToLower(u.Host)
	default:
		return config.ProxyConfig{}, fmt.Errorf("unsupported proxy link scheme %q (want https://t.me/... or tg://...)", u.Scheme)
	}
	q := u.Query()
	server := strings.TrimSpace(q.Get("server"))
	portStr := strings.TrimSpace(q.Get("port"))
	if server == "" {
		return config.ProxyConfig{}, fmt.Errorf("proxy link is missing server=")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return config.ProxyConfig{}, fmt.Errorf("proxy link has invalid port %q", portStr)
	}
	p := config.ProxyConfig{Host: server, Port: port}
	switch kind {
	case "proxy":
		p.Type = config.ProxyMTProto
		p.Secret = strings.TrimSpace(q.Get("secret"))
		if p.Secret == "" {
			return config.ProxyConfig{}, fmt.Errorf("proxy link is missing secret=")
		}
	case "socks":
		p.Type = config.ProxySOCKS5
		p.Username = q.Get("user")
		p.Password = q.Get("pass")
	default:
		return config.ProxyConfig{}, fmt.Errorf("unsupported proxy link kind %q (want proxy or socks)", kind)
	}
	if err := p.Validate(); err != nil {
		return config.ProxyConfig{}, err
	}
	return p, nil
}
