package client

import (
	"context"
	"testing"
	"time"
)

// TestProxyDialTelegram dials a Telegram DC through proxyDial and
// checks that the MTProto handshake gets a response. A direct dial
// from this environment is killed after the handshake, so a response
// here proves the proxy tunnel works.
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
	buf := make([]byte, 64)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("handshake read: %v", err)
	}
	if n == 0 {
		t.Fatal("no response from DC")
	}
	t.Logf("DC answered %d bytes, first: % x", n, buf[:min(n, 8)])
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
