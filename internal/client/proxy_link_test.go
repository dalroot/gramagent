package client

import (
	"strings"
	"testing"

	"github.com/dalroot/gramagent/internal/config"
)

func TestParseProxyLink(t *testing.T) {
	// 16 zero bytes as hex: a simple MTProto secret.
	simple := strings.Repeat("00", 16)
	// dd-prefixed secured secret: tag 0xdd + 16 bytes.
	secured := "dd" + strings.Repeat("11", 16)
	// ee-prefixed TLS secret: tag 0xee + 16 bytes + hex("google.com").
	tlsSecret := "ee" + strings.Repeat("22", 16) + "676f6f676c652e636f6d"

	valid := []struct {
		name string
		link string
		want config.ProxyConfig
	}{
		{
			"mtproto t.me simple",
			"https://t.me/proxy?server=1.2.3.4&port=443&secret=" + simple,
			config.ProxyConfig{Type: config.ProxyMTProto, Host: "1.2.3.4", Port: 443, Secret: simple},
		},
		{
			"mtproto t.me secured dd",
			"https://t.me/proxy?server=proxy.example.com&port=8443&secret=" + secured,
			config.ProxyConfig{Type: config.ProxyMTProto, Host: "proxy.example.com", Port: 8443, Secret: secured},
		},
		{
			"mtproto t.me tls ee",
			"https://t.me/proxy?server=5.6.7.8&port=443&secret=" + tlsSecret,
			config.ProxyConfig{Type: config.ProxyMTProto, Host: "5.6.7.8", Port: 443, Secret: tlsSecret},
		},
		{
			"mtproto tg://",
			"tg://proxy?server=1.2.3.4&port=443&secret=" + simple,
			config.ProxyConfig{Type: config.ProxyMTProto, Host: "1.2.3.4", Port: 443, Secret: simple},
		},
		{
			"socks t.me with auth",
			"https://t.me/socks?server=9.9.9.9&port=1080&user=alice&pass=s3cret",
			config.ProxyConfig{Type: config.ProxySOCKS5, Host: "9.9.9.9", Port: 1080, Username: "alice", Password: "s3cret"},
		},
		{
			"socks t.me no auth",
			"https://t.me/socks?server=9.9.9.9&port=1080",
			config.ProxyConfig{Type: config.ProxySOCKS5, Host: "9.9.9.9", Port: 1080},
		},
		{
			"socks tg://",
			"tg://socks?server=socks.example.org&port=1080&user=bob",
			config.ProxyConfig{Type: config.ProxySOCKS5, Host: "socks.example.org", Port: 1080, Username: "bob"},
		},
	}
	for _, tc := range valid {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseProxyLink(tc.link)
			if err != nil {
				t.Fatalf("ParseProxyLink(%q): %v", tc.link, err)
			}
			if got != tc.want {
				t.Fatalf("ParseProxyLink(%q) = %+v, want %+v", tc.link, got, tc.want)
			}
		})
	}

	invalid := []struct {
		name string
		link string
	}{
		{"empty", ""},
		{"wrong scheme", "ftp://t.me/proxy?server=1.1.1.1&port=443&secret=" + simple},
		{"wrong host", "https://example.com/proxy?server=1.1.1.1&port=443&secret=" + simple},
		{"unknown kind", "https://t.me/http?server=1.1.1.1&port=443"},
		{"missing server", "https://t.me/proxy?port=443&secret=" + simple},
		{"missing port", "https://t.me/proxy?server=1.1.1.1&secret=" + simple},
		{"port zero", "https://t.me/proxy?server=1.1.1.1&port=0&secret=" + simple},
		{"port too big", "https://t.me/proxy?server=1.1.1.1&port=70000&secret=" + simple},
		{"port not a number", "https://t.me/proxy?server=1.1.1.1&port=abc&secret=" + simple},
		{"missing secret", "https://t.me/proxy?server=1.1.1.1&port=443"},
		{"secret not hex", "https://t.me/proxy?server=1.1.1.1&port=443&secret=zzzzz"},
		{"secret wrong length", "https://t.me/proxy?server=1.1.1.1&port=443&secret=abcd"},
		{"secret bad tag", "https://t.me/proxy?server=1.1.1.1&port=443&secret=ff" + strings.Repeat("00", 16)},
	}
	for _, tc := range invalid {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			if _, err := ParseProxyLink(tc.link); err == nil {
				t.Fatalf("ParseProxyLink(%q) accepted an invalid link", tc.link)
			}
		})
	}
}

func TestDecodeMTProtoSecret(t *testing.T) {
	for _, s := range []string{
		strings.Repeat("ab", 16),                                 // simple
		"dd" + strings.Repeat("ab", 16),                          // secured
		"ee" + strings.Repeat("ab", 16) + "676f6f676c652e636f6d", // TLS + host
	} {
		if _, err := config.DecodeMTProtoSecret(s); err != nil {
			t.Fatalf("DecodeMTProtoSecret(%q): %v", s, err)
		}
	}
	for _, s := range []string{"", "zz", "abcd", "ff" + strings.Repeat("00", 16)} {
		if _, err := config.DecodeMTProtoSecret(s); err == nil {
			t.Fatalf("DecodeMTProtoSecret(%q) accepted an invalid secret", s)
		}
	}
}
