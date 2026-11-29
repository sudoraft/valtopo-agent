package localui

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/auth"
	"github.com/sudoraft/valtopo-agent/internal/buildinfo"
	"github.com/sudoraft/valtopo-agent/internal/collector"
	"github.com/sudoraft/valtopo-agent/internal/engine"
	"github.com/sudoraft/valtopo-agent/internal/i18n"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
	"github.com/sudoraft/valtopo-agent/internal/store"
	"github.com/sudoraft/valtopo-agent/internal/transport"
)

// apiError is the error body. Error is a key of the web UI catalog; Message, when set, is server text already
// localized for the X-Lang header (for example why enrollment failed).
type apiError struct {
	Error      string `json:"error"`
	Message    string `json:"message,omitempty"`
	RetryAfter int    `json:"retryAfter,omitempty"`
}

// writeJSON writes a JSON response.
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// writeError writes an error response.
func writeError(w http.ResponseWriter, status int, key, message string) {
	writeJSON(w, status, apiError{Error: key, Message: message})
}

// readJSON decodes the request body; on failure it writes a 400 and returns false.
func readJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "badRequest", "")
		return false
	}
	return true
}

// languageOf returns the language the web UI asked for (X-Lang), falling back to English.
func languageOf(r *http.Request) string {
	if lang := i18n.Normalize(r.Header.Get("X-Lang")); lang != "" {
		return lang
	}
	return i18n.Fallback
}

// audit records a change made through the UI.
func (s *Server) audit(r *http.Request, action, detail string) {
	actor := "admin"
	if current := s.currentSession(r); current != nil && current.user != "" {
		actor = current.user
	}
	if err := s.Store.Audit(r.Context(), actor+" @ "+clientIP(r), action, detail); err != nil {
		s.Log.Error("could not write the audit log", "error", err)
	}
}

// clientIP is the address the request came from (the local UI is never behind a proxy).
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ── Session ─────────────────────────────────────────────────────────────────

// getSession returns whether the browser is signed in and the CSRF token for the next request. An anonymous
// session is opened on first contact so the sign-in request can carry a token too. The token of a signed-in session
// is only given out at sign-in: a request that does not already carry it gets a fresh anonymous session instead.
func (s *Server) getSession(w http.ResponseWriter, r *http.Request) {
	current := s.currentSession(r)
	if current == nil {
		current = s.newSession(w, "")
	}
	wait := s.lockWait(clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": current.user != "", "csrf": current.csrf, "user": current.user,
		"version": buildinfo.Version, "hostname": collector.Hostname(), "lockedSeconds": max(0, int(wait.Seconds())),
	})
}

// locked answers 429 while password checks are locked out for the client's address.
func (s *Server) locked(w http.ResponseWriter, r *http.Request) bool {
	wait := s.lockWait(clientIP(r))
	if wait <= 0 {
		return false
	}
	writeJSON(w, http.StatusTooManyRequests, apiError{Error: "login.locked", RetryAfter: int(wait.Seconds()) + 1})
	return true
}

// login checks the administrator password. After 5 failures every further failure doubles the wait (up to 15 min).
// Failures are counted per client address (lockout.go), so one client cannot lock out the others.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var request struct{ Username, Password string }
	if !readJSON(w, r, &request) {
		return
	}
	// A locked-out client is answered before it can compete for the verification slot.
	if s.locked(w, r) {
		return
	}
	// Another sign-in is being verified: answer like a lockout instead of queueing (the wait is a second).
	// The lockout is read again while holding verifyMu, so a failure counted by a parallel request is always seen.
	if !s.verifyMu.TryLock() {
		writeJSON(w, http.StatusTooManyRequests, apiError{Error: "login.locked", RetryAfter: 1})
		return
	}
	defer s.verifyMu.Unlock()
	if s.locked(w, r) {
		return
	}
	// The session counts as signed in from before the password hash was read: a password reset that lands while this
	// request is being verified against the old hash then ends the session like every other one.
	started := time.Now()
	admin, err := s.Store.Admin(r.Context())
	ok := false
	if err == nil {
		ok, _ = auth.VerifyPassword(request.Password, admin.PasswordHash)
		ok = ok && subtle.ConstantTimeCompare([]byte(request.Username), []byte(admin.Username)) == 1
	}
	if !ok {
		s.countFailure(clientIP(r))
		s.Log.Warn("failed sign-in to the local UI", "ip", clientIP(r))
		writeError(w, http.StatusUnauthorized, "login.failed", "")
		return
	}
	s.resetFailures(clientIP(r))
	s.dropSession(w, r)
	current := s.newSession(w, admin.Username)
	s.mu.Lock()
	current.authAt = started
	s.mu.Unlock()
	_ = s.Store.TouchAdminLogin(r.Context())
	if err := s.Store.Audit(r.Context(), admin.Username+" @ "+clientIP(r), "login", ""); err != nil {
		s.Log.Error("could not write the audit log", "error", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "csrf": current.csrf, "user": current.user})
}

// logout ends the session.
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.dropSession(w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ── Status and data ─────────────────────────────────────────────────────────

// statusView is the status shown in the header and on the overview page.
type statusView struct {
	engine.Status
	Disconnecting bool   `json:"disconnecting"`
	LastError     string `json:"lastError,omitempty"`
	// IPDenied is set when the last delivery failed because the server does not accept this machine's IP address;
	// DeniedIP is the address the server saw, when it sent one.
	IPDenied bool   `json:"ipDenied,omitempty"`
	DeniedIP string `json:"deniedIp,omitempty"`
	Version  string `json:"version"`
	Platform string `json:"platform"`
	Hostname string `json:"hostname"`
}

// statusOf builds the status view in the requested language.
func (s *Server) statusOf(ctx context.Context, lang string) statusView {
	status := engine.ReadStatus(ctx, s.Store)
	if status.Server == "" {
		status.Server = s.Server
	}
	s.mu.Lock()
	disconnecting := s.disconnecting
	s.mu.Unlock()
	view := statusView{Status: status, Disconnecting: disconnecting, Version: buildinfo.Version, Platform: platformName(), Hostname: collector.Hostname()}
	if status.LastError != nil {
		view.LastError = status.LastError.In(lang)
		switch status.LastError.Key {
		case transport.ErrIPDenied.Key:
			view.IPDenied = true
		case "error.ipDeniedAt":
			view.IPDenied, view.DeniedIP = true, status.LastError.Args["ip"]
		}
	}
	return view
}

// getStatus returns the connection, queue and enrollment status.
func (s *Server) getStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.statusOf(r.Context(), languageOf(r)))
}

// collectorView is one collector as the UI shows it.
type collectorView struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	Enabled     bool      `json:"enabled"`
	IntervalSec int64     `json:"intervalSec"`
	MinSec      int64     `json:"minSec"`
	State       string    `json:"state"`
	Reason      string    `json:"reason,omitempty"`
	Hint        string    `json:"hint,omitempty"`
	CheckedAt   time.Time `json:"checkedAt"`
}

// minInterval is the lower bound of a collector's interval: samples are taken every 30 s, and the inventory is not
// collected more often than every 5 minutes.
func minInterval(c collector.Collector) time.Duration {
	if c.Kind() == collector.KindInventory {
		return 5 * time.Minute
	}
	return protocol.MinRequestInterval
}

// collectorViews returns every collector with its settings and last state.
func (s *Server) collectorViews(ctx context.Context, lang string) ([]collectorView, error) {
	configs, err := s.Store.Collectors(ctx)
	if err != nil {
		return nil, err
	}
	views := []collectorView{}
	for _, c := range s.Engine.Collectors {
		config := configs[c.ID()]
		view := collectorView{
			ID: c.ID(), Kind: "metric", Enabled: config.Enabled, IntervalSec: int64(config.Interval / time.Second),
			MinSec: int64(minInterval(c) / time.Second), State: config.State, Hint: c.Hint(), CheckedAt: config.CheckedAt,
		}
		switch c.Kind() {
		case collector.KindInventory:
			view.Kind = "inventory"
		case collector.KindLocal:
			view.Kind = "local"
		}
		if config.Reason != nil {
			view.Reason = config.Reason.In(lang)
		}
		views = append(views, view)
	}
	return views, nil
}

// getSnapshot returns everything the overview, topology and inventory pages draw: host information, the latest
// metric of every collector, the package summary, collector states and the status.
func (s *Server) getSnapshot(w http.ResponseWriter, r *http.Request) {
	ctx, lang := r.Context(), languageOf(r)
	collectors, err := s.collectorViews(ctx, lang)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "")
		return
	}
	packages := map[string]any{"manager": "", "count": 0}
	if list := s.Engine.Packages(ctx); list != nil {
		packages = map[string]any{"manager": list.Manager, "count": len(list.Items)}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": s.statusOf(ctx, lang), "host": s.Engine.Host(ctx), "latest": s.Engine.LatestSample(),
		"packages": packages, "collectors": collectors, "history": s.Engine.History(), "monitor": s.monitorSummary(ctx, lang),
	})
}

// getPackages returns the latest package list sorted by name.
func (s *Server) getPackages(w http.ResponseWriter, r *http.Request) {
	list := s.Engine.Packages(r.Context())
	if list == nil {
		writeJSON(w, http.StatusOK, map[string]any{"manager": "", "items": []protocol.Package{}})
		return
	}
	items := protocol.FullPackages(list.Items)
	writeJSON(w, http.StatusOK, map[string]any{"manager": list.Manager, "items": items})
}

// putCollectors switches collectors on or off and changes their intervals; changes go to the audit log.
func (s *Server) putCollectors(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Items []struct {
			ID          string `json:"id"`
			Enabled     bool   `json:"enabled"`
			IntervalSec int64  `json:"intervalSec"`
		} `json:"items"`
	}
	if !readJSON(w, r, &request) {
		return
	}
	ctx := r.Context()
	configs, err := s.Store.Collectors(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "")
		return
	}
	known := map[string]collector.Collector{}
	for _, c := range s.Engine.Collectors {
		known[c.ID()] = c
	}
	changes := []string{}
	for _, item := range request.Items {
		c, ok := known[item.ID]
		if !ok {
			continue
		}
		// The seconds are clamped before the multiplication, which would overflow for a huge value.
		interval := max(minInterval(c), time.Duration(max(0, min(item.IntervalSec, 24*60*60)))*time.Second)
		previous := configs[item.ID]
		if previous.Enabled == item.Enabled && previous.Interval == interval {
			continue
		}
		if err := s.Store.SetCollector(ctx, item.ID, item.Enabled, interval); err != nil {
			writeError(w, http.StatusInternalServerError, "internal", "")
			return
		}
		changes = append(changes, fmt.Sprintf("%s: %t/%s", item.ID, item.Enabled, interval))
	}
	if len(changes) > 0 {
		s.audit(r, "collectorsChanged", strings.Join(changes, ", "))
		// Collect right away so the UI shows the effect without waiting for the next tick.
		go func() {
			background := context.WithoutCancel(ctx)
			s.Engine.Sample(background)
			s.Engine.CollectInventory(background, false)
		}()
	}
	views, _ := s.collectorViews(ctx, languageOf(r))
	writeJSON(w, http.StatusOK, views)
}

// privacyView holds the privacy patterns, one glob per entry.
type privacyView struct {
	Mounts     []string `json:"mounts"`
	Interfaces []string `json:"interfaces"`
	Packages   []string `json:"packages"`
}

// getPrivacy returns the privacy patterns.
func (s *Server) getPrivacy(w http.ResponseWriter, r *http.Request) {
	filters := engine.LoadFilters(r.Context(), s.Store)
	writeJSON(w, http.StatusOK, privacyView{filters.Mounts, filters.Interfaces, filters.Packages})
}

// putPrivacy stores the privacy patterns and recomputes the inventory, since package patterns change it.
func (s *Server) putPrivacy(w http.ResponseWriter, r *http.Request) {
	var request privacyView
	if !readJSON(w, r, &request) {
		return
	}
	ctx := r.Context()
	if err := s.Engine.SetFilters(ctx, collector.Filters{Mounts: request.Mounts, Interfaces: request.Interfaces, Packages: request.Packages}); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "")
		return
	}
	s.audit(r, "privacyChanged", "")
	go s.Engine.CollectInventory(context.WithoutCancel(ctx), true)
	filters := engine.LoadFilters(ctx, s.Store)
	writeJSON(w, http.StatusOK, privacyView{filters.Mounts, filters.Interfaces, filters.Packages})
}

// putDisplayName stores the panel name the administrator suggests for this machine. It goes to Valtopo with the
// next inventory (the inventory is marked pending); a name set in the panel takes precedence over it.
func (s *Server) putDisplayName(w http.ResponseWriter, r *http.Request) {
	var request struct {
		DisplayName string `json:"displayName"`
	}
	if !readJSON(w, r, &request) {
		return
	}
	name := strings.TrimSpace(request.DisplayName)
	if len([]rune(name)) > 200 {
		writeError(w, http.StatusBadRequest, "badRequest", "")
		return
	}
	ctx := r.Context()
	if err := s.Store.SetSetting(ctx, engine.KeyDisplayName, name); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "")
		return
	}
	s.audit(r, "displayNameChanged", name)
	go s.Engine.CollectInventory(context.WithoutCancel(ctx), true)
	writeJSON(w, http.StatusOK, s.statusOf(ctx, languageOf(r)))
}

// previewSamples is how many samples the preview shows; the rest have the same shape and are only counted.
const previewSamples = 5

// getPreview returns the JSON of the next report and, when one is pending, the next inventory.
func (s *Server) getPreview(w http.ResponseWriter, r *http.Request) {
	report, inventory := Preview(r.Context(), s.Engine)
	writeJSON(w, http.StatusOK, map[string]string{"report": report, "inventory": inventory})
}

// Preview returns the indented JSON of the next report and of the pending inventory (empty when none). The CLI
// "preview" command prints the same text.
func Preview(ctx context.Context, eng *engine.Engine) (string, string) {
	report := ""
	if request, _, err := eng.BuildReport(ctx); err == nil {
		total := len(request.Samples)
		if total > previewSamples {
			request.Samples = request.Samples[:previewSamples]
		}
		data, _ := json.MarshalIndent(request, "", "  ")
		report = string(data)
		if total > previewSamples {
			report += fmt.Sprintf("\n\n… +%d samples", total-previewSamples)
		}
	}
	if !eng.InventoryPending(ctx) {
		return report, ""
	}
	inventory := ""
	if request, _, ok := eng.BuildInventory(ctx); ok {
		if request.Packages != nil {
			request.Packages.Added = previewPackages(request.Packages.Added)
			request.Packages.Removed = previewPackages(request.Packages.Removed)
		}
		data, _ := json.MarshalIndent(request, "", "  ")
		inventory = string(data)
	}
	return report, inventory
}

// previewPackages shortens a long package list to 20 entries and notes how many were left out.
func previewPackages(list []protocol.Package) []protocol.Package {
	if len(list) <= 20 {
		return list
	}
	return append(list[:20:20], protocol.Package{Name: fmt.Sprintf("… +%d", len(list)-20)})
}

// getLogs returns the agent log and the audit log.
func (s *Server) getLogs(w http.ResponseWriter, r *http.Request) {
	entries, err := s.Store.AuditLog(r.Context(), 200)
	if err != nil {
		entries = []store.AuditEntry{}
	}
	lines := []string{}
	if s.Logs != nil {
		lines = s.Logs.Lines()
	}
	type auditView struct {
		At     time.Time `json:"at"`
		Actor  string    `json:"actor"`
		Action string    `json:"action"`
		Detail string    `json:"detail"`
	}
	audit := make([]auditView, 0, len(entries))
	for _, entry := range entries {
		audit = append(audit, auditView{entry.At, entry.Actor, entry.Action, entry.Detail})
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": lines, "audit": audit})
}

// ── Maintenance ─────────────────────────────────────────────────────────────

// changePassword sets a new password once the current one is verified and signs out every other session.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var request struct{ Current, New string }
	if !readJSON(w, r, &request) {
		return
	}
	admin, err := s.Store.Admin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "")
		return
	}
	// The current password is guessed no faster than at the sign-in page: the same counter and lockout apply.
	s.verifyMu.Lock()
	if s.locked(w, r) {
		s.verifyMu.Unlock()
		return
	}
	ok, _ := auth.VerifyPassword(request.Current, admin.PasswordHash)
	if ok {
		s.resetFailures(clientIP(r))
	} else {
		s.countFailure(clientIP(r))
	}
	s.verifyMu.Unlock()
	if !ok {
		s.Log.Warn("wrong current password when changing the password", "ip", clientIP(r))
		writeError(w, http.StatusBadRequest, "maintenance.wrongPassword", "")
		return
	}
	if len([]rune(request.New)) < auth.MinPasswordLength || len(request.New) > 256 {
		writeError(w, http.StatusBadRequest, "maintenance.passwordShort", "")
		return
	}
	hash, err := auth.HashPassword(request.New)
	if err != nil || s.Store.SetAdminPassword(r.Context(), admin.Username, hash) != nil {
		writeError(w, http.StatusInternalServerError, "internal", "")
		return
	}
	// The other sessions end below; this one stays signed in (it has just proved the password).
	s.passwordChanged(s.sessionOf(r))
	s.audit(r, "passwordChanged", "")
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		s.mu.Lock()
		for id, existing := range s.sessions {
			if id != cookie.Value && existing.user != "" {
				delete(s.sessions, id)
			}
		}
		s.mu.Unlock()
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// connectTimeout bounds an enrollment started from the UI.
const connectTimeout = 45 * time.Second

// connect enrolls with Valtopo using an enrollment token (Token ID and Token Secret): the first connection of a
// standalone agent, a new connection after a revocation, or a move to another environment.
func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	var request struct {
		TokenID     string `json:"tokenId"`
		TokenSecret string `json:"tokenSecret"`
	}
	if !readJSON(w, r, &request) {
		return
	}
	// Shorter than the server's WriteTimeout, so a slow enrollment still answers with its error.
	ctx, cancel := context.WithTimeout(r.Context(), connectTimeout)
	defer cancel()
	if identity, err := s.Store.Identity(ctx); err == nil && !identity.Revoked {
		writeError(w, http.StatusConflict, "connection.alreadyConnected", "")
		return
	}
	enrollment, err := engine.Enroll(ctx, s.Store, s.Server, request.TokenID, request.TokenSecret)
	var ipDenied *transport.IPDeniedError
	if errors.As(err, &ipDenied) {
		// The UI shows its own explanation with the address the server saw, so the administrator can allow it.
		s.Log.Error("enrollment failed", "error", err)
		writeError(w, http.StatusBadRequest, "connection.ipDenied", ipDenied.IP)
		return
	}
	if err != nil {
		s.Log.Error("enrollment failed", "error", err)
		writeError(w, http.StatusBadRequest, "connection.connectFailed", i18n.Localize(languageOf(r), err))
		return
	}
	s.audit(r, "connected", enrollment.Identity.AgentID+" · "+enrollment.EnvironmentName)
	go s.Engine.CollectInventory(context.WithoutCancel(r.Context()), true)
	writeJSON(w, http.StatusOK, map[string]string{"agentId": enrollment.Identity.AgentID, "environmentName": enrollment.EnvironmentName})
}

// pause pauses or resumes sending. While paused nothing is queued or sent; the local UI keeps working.
func (s *Server) pause(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Paused bool `json:"paused"`
	}
	if !readJSON(w, r, &request) {
		return
	}
	if _, err := s.Store.Identity(r.Context()); err != nil {
		writeError(w, http.StatusConflict, "connection.notConnected", "")
		return
	}
	if err := engine.SetPaused(r.Context(), s.Store, request.Paused); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "")
		return
	}
	action := "resumed"
	if request.Paused {
		action = "paused"
	}
	s.audit(r, action, "")
	writeJSON(w, http.StatusOK, s.statusOf(r.Context(), languageOf(r)))
}

// disconnect tells the server this machine leaves Valtopo and deletes the local identity. It may have to wait for
// the server's 30-second slot, so it runs in the background and the UI follows the "disconnecting" flag.
func (s *Server) disconnect(w http.ResponseWriter, r *http.Request) {
	if _, err := s.Store.Identity(r.Context()); err != nil {
		writeError(w, http.StatusConflict, "connection.notConnected", "")
		return
	}
	s.mu.Lock()
	if s.disconnecting {
		s.mu.Unlock()
		writeJSON(w, http.StatusAccepted, map[string]bool{"disconnecting": true})
		return
	}
	s.disconnecting = true
	s.mu.Unlock()
	s.audit(r, "disconnected", "")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if _, err := s.Engine.Disconnect(ctx); err != nil {
			s.Log.Error("disconnect failed", "error", err)
		}
		s.mu.Lock()
		s.disconnecting = false
		s.mu.Unlock()
	}()
	writeJSON(w, http.StatusAccepted, map[string]bool{"disconnecting": true})
}

// getAccess returns how the UI is exposed, read-only: it comes from config.yaml, which only the machine's
// administrators can edit, so a browser session can never widen who may reach the UI.
func (s *Server) getAccess(w http.ResponseWriter, _ *http.Request) {
	scheme := "http"
	if s.secure {
		scheme = "https"
	}
	allowed := s.Config.AllowedIPs
	if allowed == nil {
		allowed = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"host": s.Config.Host, "port": s.Config.Port, "scheme": scheme, "local": s.Config.Local(),
		"allowedIps": allowed, "customCertificate": s.Config.TLS.CertFile != "", "configPath": s.ConfigPath,
		"sessionIdleSec": int64(s.Config.SessionIdle / time.Second), "sessionLifetimeSec": int64(s.Config.SessionLifetime / time.Second),
	})
}

// checkUpdate asks GitHub for the latest release, only when the administrator presses the button. The agent never
// updates itself; new releases are installed with the install script, which verifies the signature.
func (s *Server) checkUpdate(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/sudoraft/valtopo-agent/releases/latest", nil)
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", buildinfo.UserAgent())
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		writeError(w, http.StatusBadGateway, "maintenance.updateFailed", "")
		return
	}
	defer response.Body.Close()
	var release struct {
		TagName string `json:"tag_name"`
	}
	if response.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&release) != nil || release.TagName == "" {
		writeError(w, http.StatusBadGateway, "maintenance.updateFailed", "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"latest": release.TagName, "current": buildinfo.Version})
}
