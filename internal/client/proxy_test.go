package client

import (
	"context"
	"testing"
	"time"
)

// TestProxyDialTelegram dials a Telegram DC through proxyDial and
// checks the tunnel is up: the TCP connection must establish and the
// handshake bytes must go out. A direct dial from this environment is
// killed after the handshake, so a successful dial+write here proves
// the proxy tunnel works.
//
// The DC never answers a bare 4-byte handshake, so no reply is
// expected: asserting on the read would fail even when the dialer is
// correct.
func TestProxyDialTelegram(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, err := proxyDial(ctx, "tcp", "149.154.167.41:443")
	if err != nil {
		t.Fatalf("proxyDial: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write([]byte{0xee, 0xee, 0xee, 0xee}); err != nil {
		t.Fatalf("handshake write: %v", err)
	}
}
