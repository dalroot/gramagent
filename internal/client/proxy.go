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

	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/dcs"
	"golang.org/x/net/proxy"

	"github.com/dalroot/gramagent/internal/config"
	"github.com/dalroot/gramagent/internal/version"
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
	tunneled, err := httpConnectTunnel(ctx, proxyURL, address, conn)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return tunneled, nil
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

// layeredDial returns the dial function for the user proxy setting,
// layered on top of proxyDial (the environment egress proxy). With
// type "none" it is exactly proxyDial: behavior is unchanged.
//
//   - socks5: SOCKS5 to the user proxy, TCP to the proxy via proxyDial.
//   - http: HTTP CONNECT to the user proxy, TCP to the proxy via proxyDial.
//     Auth comes from the setting's username/password.
//   - mtproto: not a dial function — MTProto proxies get their own
//     resolver (see resolverForProxy); this returns proxyDial as a
//     placeholder that resolverForProxy never uses.
func layeredDial(p config.ProxyConfig) dcs.DialFunc {
	switch p.Type {
	case config.ProxySOCKS5:
		return func(ctx context.Context, network, address string) (net.Conn, error) {
			fwd := dialerFunc(func(n, a string) (net.Conn, error) {
				return proxyDial(ctx, n, a)
			})
			var auth *proxy.Auth
			if p.Username != "" || p.Password != "" {
				auth = &proxy.Auth{User: p.Username, Password: p.Password}
			}
			d, err := proxy.SOCKS5("tcp", p.Addr(), auth, fwd)
			if err != nil {
				return nil, fmt.Errorf("socks5 proxy %s: %w", p.Addr(), err)
			}
			conn, err := d.Dial(network, address)
			if err != nil {
				return nil, fmt.Errorf("dial via socks5 proxy %s: %w", p.Addr(), err)
			}
			return conn, nil
		}
	case config.ProxyHTTP:
		return func(ctx context.Context, network, address string) (net.Conn, error) {
			// httpConnectDial dials the proxy host directly; route that
			// TCP leg through the egress proxy by using proxyDial as
			// the dialer for the CONNECT leg.
			proxyAddr := p.Addr()
			conn, err := proxyDial(ctx, "tcp", proxyAddr)
			if err != nil {
				return nil, fmt.Errorf("dial http proxy %s: %w", proxyAddr, err)
			}
			u := &url.URL{Scheme: "http", Host: proxyAddr}
			if p.Username != "" || p.Password != "" {
				u.User = url.UserPassword(p.Username, p.Password)
			}
			tunneled, err := httpConnectTunnel(ctx, u, address, conn)
			if err != nil {
				_ = conn.Close()
				return nil, fmt.Errorf("dial via http proxy %s: %w", proxyAddr, err)
			}
			return tunneled, nil
		}
	default:
		return proxyDial
	}
}

// dialerFunc adapts a plain function to proxy.Dialer (x/net/proxy has
// no adapter of its own).
type dialerFunc func(network, addr string) (net.Conn, error)

func (f dialerFunc) Dial(network, addr string) (net.Conn, error) {
	return f(network, addr)
}

// httpConnectTunnel performs the HTTP CONNECT handshake over an already
// open TCP connection to the proxy and returns the tunnelled connection.
// It shares the handshake code with httpConnectDial (which dials the
// proxy itself).
func httpConnectTunnel(ctx context.Context, proxyURL *url.URL, address string, conn net.Conn) (net.Conn, error) {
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
		return nil, fmt.Errorf("proxy CONNECT write: %w", err)
	}

	br := bufio.NewReader(conn)
	status, err := br.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("proxy CONNECT read: %w", err)
	}
	parts := strings.SplitN(strings.TrimSpace(status), " ", 3)
	if len(parts) < 2 || parts[1] != "200" {
		return nil, fmt.Errorf("proxy CONNECT rejected: %s", strings.TrimSpace(status))
	}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("proxy CONNECT read headers: %w", err)
		}
		if strings.TrimSpace(line) == "" {
			break
		}
	}
	_ = conn.SetDeadline(time.Time{})
	return &bufferedConn{Conn: conn, r: br}, nil
}

// resolverForProxy picks the gotd DC resolver for the user proxy
// setting. MTProto proxies use gotd's native MTProxy resolver (with
// the secret parsed by mtproxy.ParseSecret); everything else uses the
// plain resolver with the layered dialer. With type "none" this is
// exactly the old wiring: Plain with proxyDial.
func resolverForProxy(p config.ProxyConfig) (dcs.Resolver, error) {
	if p.Type == config.ProxyMTProto {
		secret, err := config.DecodeMTProtoSecret(p.Secret)
		if err != nil {
			return nil, fmt.Errorf("invalid mtproto secret: %w", err)
		}
		return dcs.MTProxy(p.Addr(), secret, dcs.MTProxyOptions{Dial: proxyDial})
	}
	return dcs.Plain(dcs.PlainOptions{Dial: layeredDial(p)}), nil
}

// TestProxyConnection builds a throwaway client with the given proxy
// and performs the full MTProto handshake (auth-key creation) against
// Telegram. Success proves the proxy chain reaches Telegram and, for
// MTProto proxies, that the secret is valid. It uses a temporary
// session file and never logs in; the temp file is deleted afterwards.
func TestProxyConnection(ctx context.Context, appID int, appHash string, p config.ProxyConfig) error {
	resolver, err := resolverForProxy(p)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp("", "gramagent-proxy-test-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(name)

	storage := &session.FileStorage{Path: name}
	tgClient := telegram.NewClient(appID, appHash, telegram.Options{
		SessionStorage: storage,
		Resolver:       resolver,
		Device: telegram.DeviceConfig{
			DeviceModel:    "GramAgent",
			SystemVersion:  "Linux",
			AppVersion:     version.Version,
			SystemLangCode: "en",
			LangCode:       "en",
		},
	})
	if err := tgClient.Start(ctx); err != nil {
		return fmt.Errorf("proxy test (%s %s): %w", p.Type, p.Addr(), err)
	}
	_ = tgClient.Close()
	return nil
}
