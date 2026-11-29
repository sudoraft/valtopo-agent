// Package localui is the management interface embedded in the agent: a JSON API under /api and the compiled Vue
// application (ui/, built into dist/) for everything else. Settings change only here or through the CLI; the
// Valtopo panel shows collectors read-only.
//
// Security:
//   - Only 127.0.0.1 is listened on by default. The address, port and the IP addresses allowed to connect from other
//     machines come from config.yaml (internal/config), which only the machine's administrators can edit. Any address
//     other than loopback forces HTTPS (the configured certificate, or a self-signed one).
//   - Connections from addresses outside the allowed list are closed right after accept, before TLS or HTTP.
//   - Sign-in: admin + the password generated at installation (argon2id). After 5 failures the wait doubles each time,
//     counted per client address (all loopback addresses share one counter).
//   - Sessions end after ui.session_idle without user activity (background polls do not count) and when the
//     administrator password changes, also when "valtopo-agent admin reset-password" changed it in another process.
//   - Session cookie is HttpOnly + SameSite=Strict. Every state-changing request needs the session's CSRF token in the
//     X-CSRF-Token header and a JSON body, so plain HTML forms from other sites cannot submit. Once signed in, every
//     request needs the token, reads included, and /api/session no longer hands it out: cookies are not scoped by
//     port, so a server on another local port could otherwise use the cookie it receives from the browser.
//   - The Host header is checked (DNS rebinding) and a strict Content-Security-Policy allows only the agent's own files.
package localui

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"embed"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/config"
	"github.com/sudoraft/valtopo-agent/internal/engine"
	"github.com/sudoraft/valtopo-agent/internal/logbuf"
	"github.com/sudoraft/valtopo-agent/internal/store"
)

// dist is the compiled web UI (ui/ → bun run build). It is committed so that a plain "go build" works without Node.
//
//go:embed all:dist
var dist embed.FS

const (
	sessionCookie = "vt_agent_session"
	freeAttempts  = 5
	maxLockout    = 15 * time.Minute
	maxBodyBytes  = 64 << 10
	writeTimeout  = 60 * time.Second
)

// Server is the local UI server.
type Server struct {
	Store  *store.Store
	Engine *engine.Engine
	Server string
	Logs   *logbuf.Buffer
	Log    *slog.Logger
	// Config is the ui section of config.yaml; ConfigPath is where it was read from (shown in the UI).
	Config     config.UI
	ConfigPath string

	assets fs.FS

	// verifyMu lets one argon2id verification (64 MiB) run at a time. Without it, concurrent sign-in requests
	// would all pass the lockout check before any failure is counted and could exhaust the machine's memory.
	verifyMu sync.Mutex

	mu       sync.Mutex
	sessions map[string]*session
	failures map[string]*failureBucket
	secure   bool
	// passwordAt caches when the administrator password last changed (admin.updated_at) and passwordReadAt when it
	// was read, so sessions opened before a reset from the CLI end without a database query on every request.
	passwordAt     time.Time
	passwordReadAt time.Time
	// disconnecting is true while a disconnect waits for the server's 30-second slot.
	disconnecting bool
	allowed       map[string]bool
}

// session is a browser session. It exists before sign-in too (it carries the CSRF token of the sign-in request);
// signing in replaces it with a new one.
type session struct {
	csrf     string
	user     string
	created  time.Time
	lastSeen time.Time
	// authAt is when the password was last verified for this session; a password changed after it ends the session.
	authAt time.Time
}

// backgroundHeader marks requests the web UI sends by itself (periodic refreshes). They do not keep the session
// alive, so ui.session_idle still ends the session of a forgotten open tab.
const backgroundHeader = "X-Valtopo-Background"

// passwordCacheTTL is how long the administrator's password change time is cached. A reset from the CLI ends open
// sessions within this delay.
const passwordCacheTTL = time.Second

// New prepares the server.
func New(st *store.Store, eng *engine.Engine, server string, logs *logbuf.Buffer, log *slog.Logger) (*Server, error) {
	assets, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil, err
	}
	return &Server{
		Store: st, Engine: eng, Server: server, Logs: logs, Log: log, Config: config.Default().UI,
		assets: assets, sessions: map[string]*session{}, failures: map[string]*failureBucket{},
	}, nil
}

// ListenAndServe listens on the configured address until ctx is cancelled.
// When the address is not a loopback address the UI is served over HTTPS only, and only to allowed client addresses.
func (s *Server) ListenAndServe(ctx context.Context) error {
	// VALTOPO_UI_LISTEN overrides host:port for this process only (a second agent during development, a different
	// port in a container). The allowed list and the HTTPS rule below apply to it as well.
	if override := os.Getenv("VALTOPO_UI_LISTEN"); override != "" {
		host, port, err := net.SplitHostPort(override)
		if err != nil {
			return err
		}
		number, err := strconv.Atoi(port)
		if err != nil || number < 1 || number > 65535 {
			return errors.New("VALTOPO_UI_LISTEN: invalid port " + port)
		}
		s.Config.Host, s.Config.Port = strings.Trim(host, "[]"), number
		if s.Config.Host == "" {
			s.Config.Host = config.DefaultHost
		}
	}
	address := s.Config.Address()
	host, port := s.Config.Host, strconv.Itoa(s.Config.Port)
	loopback := s.Config.Local()
	s.secure = !loopback || s.Config.TLS.CertFile != ""
	if loopback {
		// DNS rebinding: a malicious site can resolve its own name to 127.0.0.1 and make the browser call this UI.
		// The Host header must therefore be one of these names.
		// The configured address itself (127.0.0.2, for example) is allowed as well.
		s.allowed = allowedHosts(port, false, "127.0.0.1", "localhost", "::1", host)
	}
	server := &http.Server{
		Addr:              address,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
	if s.secure {
		certificate, err := s.loadCertificate(ctx, host)
		if err != nil {
			return err
		}
		server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{certificate}}
		if !loopback {
			// The same DNS-rebinding check beyond loopback: only names and addresses of this machine, the configured
			// host and the names on the certificate are accepted.
			s.allowed = allowedHosts(port, true, machineHosts(host, certificate)...)
		}
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	listener = &filteredListener{Listener: listener, allows: s.Config.Allows, log: s.Log}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	scheme := "http"
	if s.secure {
		scheme = "https"
	}
	s.Log.Info("local UI listening", "address", scheme+"://"+address, "allowedIPs", strings.Join(s.Config.AllowedIPs, ","), "config", s.ConfigPath)
	if !loopback && len(s.Config.AllowedIPs) == 0 {
		s.Log.Warn("the local UI listens beyond loopback but ui.allowed_ips is empty: only this machine can connect", "config", s.ConfigPath)
	}
	if s.secure {
		err = server.ServeTLS(listener, "", "")
	} else {
		err = server.Serve(listener)
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Handler returns the full HTTP handler (API, web UI and the shared protections).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/session", s.getSession)
	mux.HandleFunc("POST /api/login", s.csrf(s.login))
	mux.HandleFunc("POST /api/logout", s.csrf(s.logout))
	mux.HandleFunc("GET /api/status", s.private(s.getStatus))
	mux.HandleFunc("GET /api/snapshot", s.private(s.getSnapshot))
	mux.HandleFunc("GET /api/packages", s.private(s.getPackages))
	mux.HandleFunc("PUT /api/collectors", s.private(s.csrf(s.putCollectors)))
	mux.HandleFunc("GET /api/privacy", s.private(s.getPrivacy))
	mux.HandleFunc("PUT /api/privacy", s.private(s.csrf(s.putPrivacy)))
	mux.HandleFunc("GET /api/preview", s.private(s.getPreview))
	mux.HandleFunc("GET /api/logs", s.private(s.getLogs))
	mux.HandleFunc("POST /api/password", s.private(s.csrf(s.changePassword)))
	mux.HandleFunc("POST /api/connection/connect", s.private(s.csrf(s.connect)))
	mux.HandleFunc("POST /api/connection/pause", s.private(s.csrf(s.pause)))
	mux.HandleFunc("POST /api/connection/disconnect", s.private(s.csrf(s.disconnect)))
	mux.HandleFunc("PUT /api/display-name", s.private(s.csrf(s.putDisplayName)))
	mux.HandleFunc("GET /api/access", s.private(s.getAccess))
	mux.HandleFunc("POST /api/update-check", s.private(s.csrf(s.checkUpdate)))
	mux.HandleFunc("GET /api/events", s.private(s.getEvents))
	mux.HandleFunc("GET /api/", func(w http.ResponseWriter, _ *http.Request) { writeError(w, http.StatusNotFound, "notFound", "") })
	mux.HandleFunc("GET /", s.spa)
	return s.guard(mux)
}

// guard adds security headers to every response, checks the Host header and caps request bodies.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; manifest-src 'self'; form-action 'none'; frame-ancestors 'none'; base-uri 'none'")
		header.Set("X-Frame-Options", "DENY")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("Cross-Origin-Opener-Policy", "same-origin")
		header.Set("Cross-Origin-Resource-Policy", "same-origin")
		if s.secure {
			header.Set("Strict-Transport-Security", "max-age=31536000")
		}
		if s.allowed != nil && !hostAllowed(s.allowed, r.Host) {
			http.Error(w, "invalid host", http.StatusMisdirectedRequest)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

// spa serves the compiled web UI. Files with a content hash (assets/) are cached for a year; any other path returns
// index.html so client-side routes (/topology, /inventory …) work on reload.
func (s *Server) spa(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name != "" && name != "index.html" {
		if info, err := fs.Stat(s.assets, name); err == nil && !info.IsDir() {
			if strings.HasPrefix(name, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.ServeFileFS(w, r, s.assets, name)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	data, err := fs.ReadFile(s.assets, "index.html")
	if err != nil {
		http.Error(w, "web UI missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

// private requires a signed-in session.
func (s *Server) private(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if current := s.currentSession(r); current == nil || current.user == "" {
			writeError(w, http.StatusUnauthorized, "session", "")
			return
		}
		next(w, r)
	}
}

// csrf checks, in constant time, that the X-CSRF-Token header matches the session's token, and that the body is
// JSON. A cross-site HTML form can neither set a custom header nor send application/json.
func (s *Server) csrf(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := s.currentSession(r)
		if origin := r.Header.Get("Origin"); origin != "" && !strings.HasSuffix(origin, "://"+r.Host) {
			writeError(w, http.StatusForbidden, "csrf", "")
			return
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || current == nil ||
			subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(current.csrf)) != 1 {
			writeError(w, http.StatusForbidden, "csrf", "")
			return
		}
		next(w, r)
	}
}

// ── Sessions ────────────────────────────────────────────────────────────────

// currentSession returns the session named by the cookie, dropping it when it has expired or when the
// administrator password changed after it signed in. Background requests (backgroundHeader) do not count as
// activity.
func (s *Server) currentSession(r *http.Request) *session {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return nil
	}
	changedAt, known := s.passwordChangedAt(r.Context())
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.sessions[cookie.Value]
	if !ok {
		return nil
	}
	now := time.Now()
	if now.Sub(current.lastSeen) > s.Config.SessionIdle || now.Sub(current.created) > s.Config.SessionLifetime ||
		(current.user != "" && (!known || current.authAt.Before(changedAt))) {
		delete(s.sessions, cookie.Value)
		return nil
	}
	// A signed-in session needs its token in the X-CSRF-Token header on every request, reads included. Cookies are
	// not scoped by port: a program of another local user listening on 127.0.0.1:<other port> receives this cookie
	// from the administrator's browser. The token lives in the web storage of this origin (scheme, host and port),
	// which no other port can read, so the cookie alone opens nothing. The session is kept: the caller may simply be
	// someone else holding a copy of the cookie.
	if current.user != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(current.csrf)) != 1 {
		return nil
	}
	if r.Header.Get(backgroundHeader) == "" {
		current.lastSeen = now
	}
	return current
}

// sessionOf returns the cookie's session without checking or refreshing it.
func (s *Server) sessionOf(r *http.Request) *session {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessions[cookie.Value]
}

// passwordChangedAt returns when the administrator password last changed, read from the database at most once per
// passwordCacheTTL; known is false when there is no administrator record. A read error keeps the cached value.
func (s *Server) passwordChangedAt(ctx context.Context) (time.Time, bool) {
	s.mu.Lock()
	if !s.passwordReadAt.IsZero() && time.Since(s.passwordReadAt) < passwordCacheTTL {
		changedAt := s.passwordAt
		s.mu.Unlock()
		return changedAt, !changedAt.IsZero()
	}
	s.mu.Unlock()
	admin, err := s.Store.Admin(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case err == nil:
		s.passwordAt, s.passwordReadAt = admin.UpdatedAt, time.Now()
		if s.passwordAt.IsZero() {
			// A record without a readable change time must not sign everyone out.
			s.passwordAt = time.Unix(0, 1)
		}
	case errors.Is(err, store.ErrNotFound):
		s.passwordAt, s.passwordReadAt = time.Time{}, time.Now()
	}
	return s.passwordAt, !s.passwordAt.IsZero()
}

// passwordChanged records a password change made in this process: the cache is refreshed and the given session
// stays signed in.
func (s *Server) passwordChanged(current *session) {
	s.mu.Lock()
	s.passwordReadAt = time.Time{}
	if current != nil {
		current.authAt = time.Now()
	}
	s.mu.Unlock()
}

// allowedHosts builds the Host header allow-list: every name with the port, and without it when the port is the
// scheme's default (443 for HTTPS, 80 otherwise). Names are compared in lower case.
func allowedHosts(port string, secure bool, names ...string) map[string]bool {
	defaultPort := "80"
	if secure {
		defaultPort = "443"
	}
	allowed := map[string]bool{}
	for _, name := range names {
		name = strings.ToLower(strings.TrimSuffix(strings.Trim(name, "[]"), "."))
		if name == "" {
			continue
		}
		if ip := net.ParseIP(name); ip != nil && ip.IsUnspecified() {
			continue
		}
		allowed[net.JoinHostPort(name, port)] = true
		if port == defaultPort {
			if strings.Contains(name, ":") {
				allowed["["+name+"]"] = true
			} else {
				allowed[name] = true
			}
		}
	}
	return allowed
}

// hostAllowed reports whether the Host header is on the allow-list. A wildcard certificate name (*.example.com) on
// the list matches exactly one leading label, as it does in TLS.
func hostAllowed(allowed map[string]bool, host string) bool {
	host = strings.ToLower(host)
	if allowed[host] {
		return true
	}
	label, rest, found := strings.Cut(host, ".")
	return found && label != "" && !strings.ContainsAny(label, "[]:*") && allowed["*."+rest]
}

// machineHosts lists the names a browser may use for this UI beyond loopback: the loopback names (SSH tunnel), the
// configured host, the machine's host name (short and full), its interface addresses and the certificate's names
// and addresses. A DNS-rebinding attack uses a name of the attacker's own, which is none of these.
func machineHosts(host string, certificate tls.Certificate) []string {
	names := []string{"127.0.0.1", "localhost", "::1", host}
	if hostname, err := os.Hostname(); err == nil && hostname != "" {
		names = append(names, hostname)
		if short, _, found := strings.Cut(hostname, "."); found {
			names = append(names, short)
		}
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok && !ipNet.IP.IsLinkLocalUnicast() {
				names = append(names, ipNet.IP.String())
			}
		}
	}
	leaf := certificate.Leaf
	if leaf == nil && len(certificate.Certificate) > 0 {
		leaf, _ = x509.ParseCertificate(certificate.Certificate[0])
	}
	if leaf != nil {
		names = append(names, leaf.DNSNames...)
		for _, ip := range leaf.IPAddresses {
			names = append(names, ip.String())
		}
	}
	return names
}

// newSession opens a session and sets its cookie. Signing in calls this, so the old session ID becomes useless
// (session fixation).
func (s *Server) newSession(w http.ResponseWriter, user string) *session {
	id, csrf := randomToken(), randomToken()
	now := time.Now()
	current := &session{csrf: csrf, user: user, created: now, lastSeen: now, authAt: now}
	s.mu.Lock()
	// The number of sessions is capped so reloading the sign-in page cannot exhaust memory: expired sessions go
	// first, then the oldest anonymous ones. Signed-in sessions are never evicted.
	if len(s.sessions) >= maxSessions {
		s.evictSessions(now)
	}
	s.sessions[id] = current
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: id, Path: "/", HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteStrictMode})
	return current
}

// maxSessions is the most sessions kept in memory.
const maxSessions = 1000

// evictSessions makes room for a new session; the caller holds s.mu.
func (s *Server) evictSessions(now time.Time) {
	anonymous := []string{}
	for key, existing := range s.sessions {
		switch {
		case now.Sub(existing.lastSeen) > s.Config.SessionIdle || now.Sub(existing.created) > s.Config.SessionLifetime:
			delete(s.sessions, key)
		case existing.user == "":
			anonymous = append(anonymous, key)
		}
	}
	sort.Slice(anonymous, func(i, j int) bool {
		return s.sessions[anonymous[i]].lastSeen.Before(s.sessions[anonymous[j]].lastSeen)
	})
	for _, key := range anonymous {
		if len(s.sessions) < maxSessions*9/10 {
			break
		}
		delete(s.sessions, key)
	}
}

// dropSession removes the cookie's session.
func (s *Server) dropSession(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		s.mu.Lock()
		delete(s.sessions, cookie.Value)
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteStrictMode})
}

// randomToken returns 32 random bytes in hex.
func randomToken() string {
	buffer := make([]byte, 32)
	_, _ = rand.Read(buffer)
	return hex.EncodeToString(buffer)
}

// filteredListener closes connections from client addresses that are not allowed, before any TLS or HTTP happens.
type filteredListener struct {
	net.Listener
	allows func(netip.Addr) bool
	log    *slog.Logger

	mu     sync.Mutex
	logged map[netip.Addr]time.Time
}

// Accept returns the next allowed connection.
func (l *filteredListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		// The zone of a link-local IPv6 client (fe80::1%eth0) is dropped: a prefix in ui.allowed_ips never matches an
		// address that carries one.
		addrPort, err := netip.ParseAddrPort(conn.RemoteAddr().String())
		addr := addrPort.Addr().WithZone("")
		if err == nil && l.allows(addr) {
			return conn, nil
		}
		_ = conn.Close()
		l.denied(addr)
	}
}

// denied logs a refused address at most once an hour, so a scanner cannot flood the log.
func (l *filteredListener) denied(addr netip.Addr) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.logged == nil || len(l.logged) > 1000 {
		l.logged = map[netip.Addr]time.Time{}
	}
	if last, ok := l.logged[addr]; ok && time.Since(last) < time.Hour {
		return
	}
	l.logged[addr] = time.Now()
	l.log.Warn("local UI connection refused: address not in ui.allowed_ips", "ip", addr.Unmap().String())
}
