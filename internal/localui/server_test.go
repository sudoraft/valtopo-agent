package localui

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/auth"
	"github.com/sudoraft/valtopo-agent/internal/engine"
	"github.com/sudoraft/valtopo-agent/internal/store"
)

// newTestServer prepares a server on a temporary database; the administrator password is "correct horse battery".
func newTestServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "agent.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	hash, _ := auth.HashPassword("correct horse battery")
	st.SetAdminPassword(context.Background(), "admin", hash)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	eng, err := engine.New(context.Background(), st, "https://example.invalid", log)
	if err != nil {
		t.Fatal(err)
	}
	server, err := New(st, eng, "https://example.invalid", nil, log)
	if err != nil {
		t.Fatal(err)
	}
	server.allowed = map[string]bool{"127.0.0.1:7878": true}
	return server, server.Handler()
}

// client keeps the session cookie and CSRF token between requests.
type client struct {
	t       *testing.T
	handler http.Handler
	cookies []*http.Cookie
	csrf    string
	// remote is the client address (httptest's 192.0.2.1:1234 when empty); header is sent with every request.
	remote string
	header http.Header
}

// do sends a request; a non-nil body is sent as JSON with the CSRF header unless csrf is false.
func (c *client) do(method, path string, body any, csrf bool) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		reader = strings.NewReader(string(data))
	}
	request := httptest.NewRequest(method, "http://127.0.0.1:7878"+path, reader)
	request.Host = "127.0.0.1:7878"
	if c.remote != "" {
		request.RemoteAddr = c.remote
	}
	for name, values := range c.header {
		request.Header[name] = values
	}
	// Like the web UI, the token goes with every request; csrf false leaves it off a request with a body.
	if c.csrf != "" && (body == nil || csrf) {
		request.Header.Set("X-CSRF-Token", c.csrf)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	for _, cookie := range c.cookies {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	c.handler.ServeHTTP(recorder, request)
	// Like a browser: the last Set-Cookie of a name wins, and an expired cookie is removed.
	for _, cookie := range recorder.Result().Cookies() {
		kept := c.cookies[:0]
		for _, existing := range c.cookies {
			if existing.Name != cookie.Name {
				kept = append(kept, existing)
			}
		}
		c.cookies = kept
		if cookie.MaxAge >= 0 {
			c.cookies = append(c.cookies, cookie)
		}
	}
	var payload struct{ Csrf string }
	if json.Unmarshal(recorder.Body.Bytes(), &payload) == nil && payload.Csrf != "" {
		c.csrf = payload.Csrf
	}
	return recorder
}

// TestHostCheck rejects foreign Host headers (DNS rebinding).
func TestHostCheck(t *testing.T) {
	_, handler := newTestServer(t)
	request := httptest.NewRequest(http.MethodGet, "http://evil.example/api/session", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusMisdirectedRequest {
		t.Fatalf("a foreign Host must be rejected: %d", recorder.Code)
	}
}

// TestLoginFlow covers CSRF, sign-in, session renewal, private endpoints and the lockout.
func TestLoginFlow(t *testing.T) {
	server, handler := newTestServer(t)
	c := &client{t: t, handler: handler}
	if response := c.do(http.MethodGet, "/api/status", nil, false); response.Code != http.StatusUnauthorized {
		t.Fatalf("status must need a session: %d", response.Code)
	}
	c.do(http.MethodGet, "/api/session", nil, false)
	before := c.cookies[0].Value
	credentials := map[string]string{"username": "admin", "password": "correct horse battery"}
	if response := c.do(http.MethodPost, "/api/login", credentials, false); response.Code != http.StatusForbidden {
		t.Fatalf("sign-in without a CSRF token must be rejected: %d", response.Code)
	}
	if response := c.do(http.MethodPost, "/api/login", credentials, true); response.Code != http.StatusOK {
		t.Fatalf("sign-in with the right password must succeed: %d %s", response.Code, response.Body)
	}
	if c.cookies[0].Value == before {
		t.Fatal("signing in must issue a new session ID")
	}
	if response := c.do(http.MethodGet, "/api/snapshot", nil, false); response.Code != http.StatusOK {
		t.Fatalf("snapshot must open after sign-in: %d", response.Code)
	}
	if response := c.do(http.MethodPut, "/api/privacy", map[string][]string{"mounts": {"/mnt/*"}, "interfaces": {}, "packages": {}}, false); response.Code != http.StatusUnauthorized {
		t.Fatalf("a change without the CSRF header must be rejected: %d", response.Code)
	}
	if response := c.do(http.MethodPut, "/api/privacy", map[string][]string{"mounts": {"/mnt/*"}, "interfaces": {}, "packages": {}}, true); response.Code != http.StatusOK {
		t.Fatalf("a change with the CSRF header must succeed: %d", response.Code)
	}

	anonymous := &client{t: t, handler: handler}
	anonymous.do(http.MethodGet, "/api/session", nil, false)
	server.mu.Lock()
	server.failures[failureKey("192.0.2.1")] = &failureBucket{failures: freeAttempts - 1}
	server.mu.Unlock()
	anonymous.do(http.MethodPost, "/api/login", map[string]string{"username": "admin", "password": "wrong"}, true)
	if response := anonymous.do(http.MethodPost, "/api/login", credentials, true); response.Code != http.StatusTooManyRequests {
		t.Fatalf("after 5 failures even the right password must wait: %d", response.Code)
	}
}

// TestSPAFallback serves index.html for client routes and JSON 404 for unknown API paths.
func TestSPAFallback(t *testing.T) {
	_, handler := newTestServer(t)
	for path, want := range map[string]int{"/topology": http.StatusOK, "/inventory?kind=package": http.StatusOK, "/api/nope": http.StatusNotFound} {
		request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7878"+path, nil)
		request.Host = "127.0.0.1:7878"
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != want {
			t.Errorf("%s: got %d, want %d", path, recorder.Code, want)
		}
		if want == http.StatusOK && !strings.Contains(recorder.Body.String(), "<div id=\"app\">") {
			t.Errorf("%s did not return the web UI", path)
		}
		if csp := recorder.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
			t.Errorf("%s is missing the Content-Security-Policy", path)
		}
	}
}

// TestConnectIPDenied checks that connect takes the two token parts, rejects a malformed token before contacting the
// server, and reports a 403 AGENT_IP_DENIED answer with the address the server saw.
func TestConnectIPDenied(t *testing.T) {
	var received map[string]any
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&received)
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"code":403,"messageCode":"AGENT_IP_DENIED","message":"AGENT_IP_DENIED","error":{"ip":"198.51.100.7"}}`))
	}))
	defer backend.Close()
	server, handler := newTestServer(t)
	server.Server = backend.URL
	c := &client{t: t, handler: handler}
	c.do(http.MethodGet, "/api/session", nil, false)
	c.do(http.MethodPost, "/api/login", map[string]string{"username": "admin", "password": "correct horse battery"}, true)

	response := c.do(http.MethodPost, "/api/connection/connect", map[string]string{"tokenId": "vt_enr_old"}, true)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "connection.connectFailed") || received != nil {
		t.Fatalf("a malformed token must be rejected locally: %d %s", response.Code, response.Body)
	}

	token := map[string]string{"tokenId": "vt_id_8Qm3Lw7aC2RkPz9xYt4N", "tokenSecret": "vt_sec_" + strings.Repeat("a", 40)}
	response = c.do(http.MethodPost, "/api/connection/connect", token, true)
	var body struct{ Error, Message string }
	json.Unmarshal(response.Body.Bytes(), &body)
	if response.Code != http.StatusBadRequest || body.Error != "connection.ipDenied" || body.Message != "198.51.100.7" {
		t.Fatalf("an IP denial must name the address: %d %s", response.Code, response.Body)
	}
	if received["tokenId"] != token["tokenId"] || received["tokenSecret"] != token["tokenSecret"] || received["token"] != nil {
		t.Fatalf("the enroll body must carry tokenId and tokenSecret: %v", received)
	}
	if _, err := server.Store.Identity(context.Background()); err == nil {
		t.Fatal("a denied enrollment must not store an identity")
	}
}

// TestFilteredListener checks that a connection from an address outside ui.allowed_ips is closed before any HTTP.
func TestFilteredListener(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var allow atomic.Bool
	listener := &filteredListener{Listener: inner, allows: func(netip.Addr) bool { return allow.Load() }, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	defer listener.Close()
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok") })}
	go server.Serve(listener)
	defer server.Close()

	url := "http://" + inner.Addr().String() + "/"
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	if _, err := client.Get(url); err == nil {
		t.Fatal("a denied address got an HTTP response")
	}
	allow.Store(true)
	response, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if string(body) != "ok" {
		t.Fatalf("unexpected body %q", body)
	}
}

// TestAccessEndpoint checks that the UI can read how it is exposed.
func TestAccessEndpoint(t *testing.T) {
	server, handler := newTestServer(t)
	server.ConfigPath = "/etc/test/config.yaml"
	c := &client{t: t, handler: handler}
	if recorder := c.do("GET", "/api/access", nil, false); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("access without a session: %d", recorder.Code)
	}
	c.do(http.MethodGet, "/api/session", nil, false)
	c.do(http.MethodPost, "/api/login", map[string]string{"username": "admin", "password": "correct horse battery"}, true)
	recorder := c.do("GET", "/api/access", nil, false)
	var access struct {
		Host       string   `json:"host"`
		Port       int      `json:"port"`
		Local      bool     `json:"local"`
		AllowedIPs []string `json:"allowedIps"`
		ConfigPath string   `json:"configPath"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &access); err != nil {
		t.Fatal(err)
	}
	if access.Host != "127.0.0.1" || access.Port != 7878 || !access.Local || access.AllowedIPs == nil || access.ConfigPath != "/etc/test/config.yaml" {
		t.Fatalf("unexpected access: %+v", access)
	}
}
