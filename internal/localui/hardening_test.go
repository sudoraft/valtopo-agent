package localui

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// TestLockoutPerIPv6Network checks that the addresses of one IPv6 /64 share a counter, so a client cannot get new
// free attempts by changing its address inside its own network, while another network is not affected.
func TestLockoutPerIPv6Network(t *testing.T) {
	server, handler := newTestServer(t)
	wrong := map[string]string{"username": "admin", "password": "wrong"}
	for i := 0; i < freeAttempts; i++ {
		attacker := &client{t: t, handler: handler, remote: "[2001:db8:1:2::" + string(rune('a'+i)) + "]:4000"}
		attacker.do(http.MethodGet, "/api/session", nil, false)
		if response := attacker.do(http.MethodPost, "/api/login", wrong, true); response.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d from a new address of the same /64 must still be counted: %d", i+1, response.Code)
		}
	}
	rotated := &client{t: t, handler: handler, remote: "[2001:db8:1:2:ffff::1]:4000"}
	rotated.do(http.MethodGet, "/api/session", nil, false)
	if response := rotated.do(http.MethodPost, "/api/login", credentials, true); response.Code != http.StatusTooManyRequests {
		t.Fatalf("another address of the same /64 must be locked out: %d", response.Code)
	}
	if wait := server.lockWait("2001:db8:1:3::1"); wait != 0 {
		t.Fatalf("another /64 must not be locked out: %s", wait)
	}
	for ip, want := range map[string]string{
		"::ffff:192.0.2.7": "192.0.2.7", "fe80::1%eth0": "fe80::/64", "::1": "loopback", "127.9.9.9": "loopback",
		"2001:db8:1:2::9": "2001:db8:1:2::/64", "not an address": "?",
	} {
		if got := failureKey(ip); got != want {
			t.Errorf("failureKey(%q) = %q, want %q", ip, got, want)
		}
	}
}

// TestSignInTimeIsBeforeVerification checks that a session counts as signed in from before its password was
// verified: a password reset that lands during the verification must be newer than the session and end it.
func TestSignInTimeIsBeforeVerification(t *testing.T) {
	server, handler := newTestServer(t)
	c := &client{t: t, handler: handler}
	signIn(t, c)
	server.mu.Lock()
	defer server.mu.Unlock()
	for _, existing := range server.sessions {
		if existing.user != "" && !existing.authAt.Before(existing.created) {
			t.Fatalf("authAt %s must be before the session was created (%s)", existing.authAt, existing.created)
		}
	}
}

// TestCollectorIntervalOverflow checks that a huge interval becomes the 24-hour maximum instead of wrapping around
// to the minimum.
func TestCollectorIntervalOverflow(t *testing.T) {
	server, handler := newTestServer(t)
	if len(server.Engine.Collectors) == 0 {
		t.Skip("no collectors on this platform")
	}
	id := server.Engine.Collectors[0].ID()
	c := &client{t: t, handler: handler}
	signIn(t, c)
	body := map[string]any{"items": []map[string]any{{"id": id, "enabled": true, "intervalSec": int64(1<<63 - 1)}}}
	if response := c.do(http.MethodPut, "/api/collectors", body, true); response.Code != http.StatusOK {
		t.Fatalf("unexpected answer: %d %s", response.Code, response.Body)
	}
	configs, err := server.Store.Collectors(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := configs[id].Interval; got != 24*time.Hour {
		t.Fatalf("interval = %s, want 24h", got)
	}
}

// TestHostCheckKeepsSecurityHeaders checks that the answer to a foreign Host header carries the security headers
// too.
func TestHostCheckKeepsSecurityHeaders(t *testing.T) {
	_, handler := newTestServer(t)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://evil.example/", nil))
	if recorder.Code != http.StatusMisdirectedRequest || recorder.Header().Get("X-Content-Type-Options") != "nosniff" ||
		recorder.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("unexpected answer: %d %v", recorder.Code, recorder.Header())
	}
}

// zonedAddr is a client address with an IPv6 zone, as the kernel reports link-local clients.
type zonedAddr string

func (a zonedAddr) Network() string { return "tcp" }
func (a zonedAddr) String() string  { return string(a) }

// zonedConn is a connection that only knows its remote address.
type zonedConn struct {
	net.Conn
	remote zonedAddr
}

func (c zonedConn) RemoteAddr() net.Addr { return c.remote }
func (c zonedConn) Close() error         { return nil }

// onceListener hands out its connections once and then reports that it is closed.
type onceListener struct {
	net.Listener
	conns []net.Conn
}

func (l *onceListener) Accept() (net.Conn, error) {
	if len(l.conns) == 0 {
		return nil, errors.New("closed")
	}
	conn := l.conns[0]
	l.conns = l.conns[1:]
	return conn, nil
}

// TestFilteredListenerDropsZone checks that a link-local IPv6 client is matched against the allowed prefixes
// without its zone (a prefix never contains a zoned address), and that an unparsable address is refused.
func TestFilteredListenerDropsZone(t *testing.T) {
	allowed := netip.MustParsePrefix("fe80::/10")
	inner := &onceListener{conns: []net.Conn{
		zonedConn{remote: "garbage"}, zonedConn{remote: "[2001:db8::1]:5000"}, zonedConn{remote: "[fe80::1%eth0]:5000"},
	}}
	listener := &filteredListener{Listener: inner, allows: allowed.Contains, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	conn, err := listener.Accept()
	if err != nil || conn.RemoteAddr().String() != "[fe80::1%eth0]:5000" {
		t.Fatalf("the link-local client inside the allowed prefix must be accepted: %v %v", conn, err)
	}
	if len(inner.conns) != 0 {
		t.Fatal("the other two connections must have been refused first")
	}
}

// TestReadableByOthers checks the warning condition for a certificate key file every local user can read.
func TestReadableByOthers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no permission bits on Windows")
	}
	path := filepath.Join(t.TempDir(), "key.pem")
	if err := os.WriteFile(path, []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if readableByOthers(path) {
		t.Fatal("a 0600 file is private")
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if !readableByOthers(path) {
		t.Fatal("a 0644 file is readable by everyone")
	}
}
