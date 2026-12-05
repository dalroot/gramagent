package client

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"
)

// proxyDial dials through the proxy from the environment, falling back
// to a direct connection when none is configured. The proxy is read
// from GRAMAGENT_PROXY first, then ALL_PROXY / HTTP_PROXY (and their
// lowercase forms). golang.org/x/net/proxy cannot do this: it only
// knows SOCKS, so an http:// proxy URL silently falls back to a direct
// dial — which this environment's egress then kills after the MTProto
// handshake. This dialer speaks HTTP CONNECT instead.
func proxyDial(ctx context.Context, network, address string) (net.Conn, error) {
	proxyURL := proxyURLFromEnv()
	if proxyURL == "" || noProxyMatch(address, os.Getenv("NO_PROXY"), os.Getenv("no_proxy")) {
		var d net.Dialer
		return d.DialContext(ctx, network, address)
	}
	u, err := url.Parse(proxyURL)
	if err != nil {
		return nil, fmt.Errorf("invalid proxy URL: %w", err)
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return httpConnectDial(ctx, u, address)
	default:
		return nil, fmt.Errorf("unsupported proxy scheme %q (only http/https)", u.Scheme)
	}
}

func proxyURLFromEnv() string {
	for _, name := range []string{
		"GRAMAGENT_PROXY",
		"ALL_PROXY", "all_proxy",
		"HTTP_PROXY", "http_proxy",
		"HTTPS_PROXY", "https_proxy",
	} {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v
		}
	}
	return ""
}

// httpConnectDial opens a TCP connection to the proxy, issues an HTTP
// CONNECT for address, and returns the tunnelled connection.
func httpConnectDial(ctx context.Context, proxyURL *url.URL, address string) (net.Conn, error) {
	proxyAddr := proxyURL.Host
	if _, _, err := net.SplitHostPort(proxyAddr); err != nil {
		proxyAddr = net.JoinHostPort(proxyAddr, "3128")
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, fmt.Errorf("dial proxy %s: %w", proxyURL.Host, err)
	}
	// The CONNECT handshake must not hang forever.
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	}

	var req strings.Builder
	req.WriteString("CONNECT " + address + " HTTP/1.1\r\n")
	req.WriteString("Host: " + address + "\r\n")
	if ui := proxyURL.User; ui != nil {
		pw, _ := ui.Password()
		cred := base64.StdEncoding.EncodeToString([]byte(ui.Username() + ":" + pw))
		req.WriteString("Proxy-Authorization: Basic " + cred + "\r\n")
	}
	req.WriteString("\r\n")
	if _, err := conn.Write([]byte(req.String())); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("proxy CONNECT write: %w", err)
	}

	br := bufio.NewReader(conn)
	status, err := br.ReadString('\n')
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("proxy CONNECT read: %w", err)
	}
	parts := strings.SplitN(strings.TrimSpace(status), " ", 3)
	if len(parts) < 2 || parts[1] != "200" {
		_ = conn.Close()
		return nil, fmt.Errorf("proxy CONNECT rejected: %s", strings.TrimSpace(status))
	}
	// Consume the remaining response headers.
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("proxy CONNECT read headers: %w", err)
		}
		if strings.TrimSpace(line) == "" {
			break
		}
	}
	_ = conn.SetDeadline(time.Time{})
	return &bufferedConn{Conn: conn, r: br}, nil
}

// bufferedConn is a net.Conn whose reads first drain bytes already
// buffered by the CONNECT handshake reader.
type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(b []byte) (int, error) {
	return c.r.Read(b)
}

// noProxyMatch reports whether address (host:port) is listed in a
// NO_PROXY-style value: exact host, domain suffix (.example.com) or *.
func noProxyMatch(address string, lists ...string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	for _, list := range lists {
		for _, entry := range strings.Split(list, ",") {
			entry = strings.ToLower(strings.TrimSpace(entry))
			if entry == "" {
				continue
			}
			if entry == "*" || entry == host {
				return true
			}
			if strings.HasPrefix(entry, ".") && strings.HasSuffix(host, entry) {
				return true
			}
		}
	}
	return false
}
