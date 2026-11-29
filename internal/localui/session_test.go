package localui

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/auth"
	"github.com/sudoraft/valtopo-agent/internal/engine"
)

var credentials = map[string]string{"username": "admin", "password": "correct horse battery"}

// signIn opens a session for a client and signs it in.
func signIn(t *testing.T, c *client) {
	t.Helper()
	c.do(http.MethodGet, "/api/session", nil, false)
	if response := c.do(http.MethodPost, "/api/login", credentials, true); response.Code != http.StatusOK {
		t.Fatalf("sign-in failed: %d %s", response.Code, response.Body)
	}
}

// TestLockoutPerAddress checks that one address guessing passwords locks out only itself, and that every loopback
// address shares one counter.
func TestLockoutPerAddress(t *testing.T) {
	_, handler := newTestServer(t)
	attacker := &client{t: t, handler: handler, remote: "127.0.0.5:4000"}
	attacker.do(http.MethodGet, "/api/session", nil, false)
	wrong := map[string]string{"username": "admin", "password": "wrong"}
	for i := 0; i < freeAttempts; i++ {
		attacker.do(http.MethodPost, "/api/login", wrong, true)
	}
	if response := attacker.do(http.MethodPost, "/api/login", credentials, true); response.Code != http.StatusTooManyRequests {
		t.Fatalf("the guessing address must be locked out: %d", response.Code)
	}
	otherLoopback := &client{t: t, handler: handler, remote: "[::1]:4001"}
	otherLoopback.do(http.MethodGet, "/api/session", nil, false)
	if response := otherLoopback.do(http.MethodPost, "/api/login", credentials, true); response.Code != http.StatusTooManyRequests {
		t.Fatalf("all loopback addresses must share one counter: %d", response.Code)
	}
	remote := &client{t: t, handler: handler, remote: "198.51.100.20:5000"}
	signIn(t, remote)
}

// TestBackgroundPollKeepsIdle checks that requests marked as background do not keep a session alive.
func TestBackgroundPollKeepsIdle(t *testing.T) {
	server, handler := newTestServer(t)
	server.Config.SessionIdle = time.Minute
	c := &client{t: t, handler: handler}
	signIn(t, c)
	backdate := func() {
		server.mu.Lock()
		for _, existing := range server.sessions {
			existing.lastSeen = time.Now().Add(-50 * time.Second)
		}
		server.mu.Unlock()
	}
	backdate()
	c.header = http.Header{backgroundHeader: {"1"}}
	if response := c.do(http.MethodGet, "/api/status", nil, false); response.Code != http.StatusOK {
		t.Fatalf("a background poll within the idle time must work: %d", response.Code)
	}
	server.mu.Lock()
	for _, existing := range server.sessions {
		if existing.user != "" && time.Since(existing.lastSeen) < 40*time.Second {
			t.Error("a background poll must not refresh the session")
		}
	}
	server.mu.Unlock()
	c.header = nil
	backdate()
	c.do(http.MethodGet, "/api/status", nil, false)
	server.mu.Lock()
	for _, existing := range server.sessions {
		if existing.user != "" && time.Since(existing.lastSeen) > 10*time.Second {
			t.Error("a user request must refresh the session")
		}
	}
	server.mu.Unlock()
}

// TestPasswordResetEndsSessions checks that a password reset written to the database by another process (the CLI)
// ends sessions signed in before it, while a password change through the UI keeps the session that made it.
func TestPasswordResetEndsSessions(t *testing.T) {
	server, handler := newTestServer(t)
	c := &client{t: t, handler: handler}
	signIn(t, c)
	if response := c.do(http.MethodPost, "/api/password", map[string]string{"current": "correct horse battery", "new": "another long password"}, true); response.Code != http.StatusOK {
		t.Fatalf("password change failed: %d %s", response.Code, response.Body)
	}
	time.Sleep(passwordCacheTTL + 100*time.Millisecond)
	if response := c.do(http.MethodGet, "/api/status", nil, false); response.Code != http.StatusOK {
		t.Fatalf("the session that changed the password must stay signed in: %d", response.Code)
	}

	hash, _ := auth.HashPassword("reset from the command line")
	if err := server.Store.SetAdminPassword(context.Background(), "admin", hash); err != nil {
		t.Fatal(err)
	}
	time.Sleep(passwordCacheTTL + 100*time.Millisecond)
	if response := c.do(http.MethodGet, "/api/status", nil, false); response.Code != http.StatusUnauthorized {
		t.Fatalf("a session from before the reset must end: %d", response.Code)
	}
}

// TestHostAllowList checks the Host header allow-list used beyond loopback.
func TestHostAllowList(t *testing.T) {
	allowed := allowedHosts("443", true, "192.0.2.10", "agent.example.com", "*.lan.example.com", "::1", "0.0.0.0")
	for host, want := range map[string]bool{
		"192.0.2.10:443": true, "192.0.2.10": true, "AGENT.example.com": true, "[::1]:443": true, "[::1]": true,
		"box.lan.example.com": true, "a.box.lan.example.com": false, "evil.example": false, "0.0.0.0:443": false,
	} {
		if got := hostAllowed(allowed, host); got != want {
			t.Errorf("%s: got %t, want %t", host, got, want)
		}
	}
	if hostAllowed(allowedHosts("7878", true, "agent.example.com"), "agent.example.com") {
		t.Error("without the default port the port is required")
	}
}

// TestSelfSignedCertificateFollowsHost checks that the stored certificate is reused while it fits and made again
// when the configured host is not on it.
func TestSelfSignedCertificateFollowsHost(t *testing.T) {
	server, _ := newTestServer(t)
	ctx := context.Background()
	first, err := server.certificate(ctx, "192.0.2.10")
	if err != nil {
		t.Fatal(err)
	}
	again, _ := server.certificate(ctx, "192.0.2.10")
	if string(again.Certificate[0]) != string(first.Certificate[0]) {
		t.Fatal("a matching certificate must be reused")
	}
	moved, _ := server.certificate(ctx, "192.0.2.99")
	if string(moved.Certificate[0]) == string(first.Certificate[0]) || !covers(moved, "192.0.2.99") {
		t.Fatal("a certificate that does not name the new host must be made again")
	}
	if server.Store.Setting(ctx, engine.KeyTLSCert, "") == "" {
		t.Fatal("the new certificate must be stored")
	}
}

// TestCookieAloneOpensNothing checks that a signed-in session cookie without its token gives no access and does not
// reveal the token. Cookies are not scoped by port, so a server of another local user on 127.0.0.1:<other port>
// receives the cookie from the administrator's browser.
func TestCookieAloneOpensNothing(t *testing.T) {
	_, handler := newTestServer(t)
	admin := &client{t: t, handler: handler}
	signIn(t, admin)
	thief := &client{t: t, handler: handler, cookies: append([]*http.Cookie(nil), admin.cookies...)}
	for _, path := range []string{"/api/snapshot", "/api/logs", "/api/access"} {
		if response := thief.do(http.MethodGet, path, nil, false); response.Code != http.StatusUnauthorized {
			t.Fatalf("%s must need the token as well as the cookie: %d", path, response.Code)
		}
	}
	response := thief.do(http.MethodGet, "/api/session", nil, false)
	if response.Code != http.StatusOK || strings.Contains(response.Body.String(), `"authenticated":true`) || thief.csrf == admin.csrf {
		t.Fatalf("/api/session must not hand out the token of a signed-in session: %s", response.Body)
	}
	thief.csrf = "wrong"
	thief.cookies = append([]*http.Cookie(nil), admin.cookies...)
	if response := thief.do(http.MethodGet, "/api/snapshot", nil, false); response.Code != http.StatusUnauthorized {
		t.Fatalf("a wrong token must be refused: %d", response.Code)
	}
	if response := admin.do(http.MethodGet, "/api/snapshot", nil, false); response.Code != http.StatusOK {
		t.Fatalf("the administrator's session must survive the attempts: %d", response.Code)
	}
	if response := admin.do(http.MethodGet, "/api/session", nil, false); !strings.Contains(response.Body.String(), `"authenticated":true`) {
		t.Fatalf("with its token the session must still be signed in: %s", response.Body)
	}
}
