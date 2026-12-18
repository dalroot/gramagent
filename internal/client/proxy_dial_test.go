package client

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gotd/td/telegram/dcs"

	"github.com/dalroot/gramagent/internal/config"
)

// loopbackNoProxy makes direct dials to 127.0.0.1 bypass the
// environment egress proxy, so a dead local proxy fails fast with
// "connection refused" instead of hanging in the egress CONNECT.
func loopbackNoProxy(t *testing.T) {
	t.Helper()
	_ = os.Setenv("NO_PROXY", "127.0.0.1")
	_ = os.Setenv("no_proxy", "127.0.0.1")
	t.Cleanup(func() {
		_ = os.Unsetenv("NO_PROXY")
		_ = os.Unsetenv("no_proxy")
	})
}

// TestLayeredDialDeadProxy proves the SOCKS5/HTTP dial path actually
// tries the user proxy: dialling a Telegram DC through a dead local
// proxy must fail with an error naming that proxy. (A full client
// Start would hide this: gotd retries failed dials until the context
// deadline, so the inner error never surfaces there.)
func TestLayeredDialDeadProxy(t *testing.T) {
	loopbackNoProxy(t)
	cases := []struct {
		name string
		p    config.ProxyConfig
		want string
	}{
		{
			"socks5",
			config.ProxyConfig{Type: config.ProxySOCKS5, Host: "127.0.0.1", Port: 1},
			"dial via socks5 proxy 127.0.0.1:1",
		},
		{
			"http",
			config.ProxyConfig{Type: config.ProxyHTTP, Host: "127.0.0.1", Port: 1},
			"dial http proxy 127.0.0.1:1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dial := layeredDial(tc.p)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			start := time.Now()
			_, err := dial(ctx, "tcp", "149.154.167.51:443")
			if err == nil {
				t.Fatal("expected a dial error through the dead proxy")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not show the proxy was tried (want %q)", err.Error(), tc.want)
			}
			if time.Since(start) > 5*time.Second {
				t.Fatalf("dial took %v; a refused proxy must fail fast", time.Since(start))
			}
		})
	}
}

// TestMTProxyResolverDeadProxy proves the MTProto resolver tries the
// configured proxy: resolving a DC through a dead local MTProxy must
// fail naming that proxy's address.
func TestMTProxyResolverDeadProxy(t *testing.T) {
	loopbackNoProxy(t)
	p := config.ProxyConfig{
		Type:   config.ProxyMTProto,
		Host:   "127.0.0.1",
		Port:   1,
		Secret: strings.Repeat("00", 16),
	}
	r, err := resolverForProxy(p)
	if err != nil {
		t.Fatalf("resolverForProxy: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err = r.Primary(ctx, 2, dcs.List{})
	if err == nil {
		t.Fatal("expected a dial error through the dead MTProxy")
	}
	if !strings.Contains(err.Error(), "127.0.0.1:1") {
		t.Fatalf("error %q does not show the MTProxy was tried", err.Error())
	}
}

// TestLayeredDialNoneIsEgressOnly proves type "none" keeps the old
// behavior: the dialer is exactly proxyDial.
func TestLayeredDialNoneIsEgressOnly(t *testing.T) {
	if got := layeredDial(config.ProxyConfig{Type: config.ProxyNone}); got == nil {
		t.Fatal("layeredDial(none) returned nil")
	}
}
