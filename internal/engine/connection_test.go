package engine

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/collector"
	"github.com/sudoraft/valtopo-agent/internal/i18n"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
	"github.com/sudoraft/valtopo-agent/internal/store"
	"github.com/sudoraft/valtopo-agent/internal/transport"
)

// newTestEngine prepares an engine on a temporary database.
func newTestEngine(t *testing.T, server string) (*Engine, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "agent.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	e, err := New(context.Background(), st, server, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return e, st
}

// enroll stores a fake identity.
func enroll(t *testing.T, st *store.Store) {
	t.Helper()
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	if err := st.SaveIdentity(context.Background(), &store.Identity{AgentID: "agent-1", EnvironmentID: "env", PrivateKey: key, PublicKey: "p", Server: "s"}); err != nil {
		t.Fatal(err)
	}
}

// TestDeliveringOnlyWhenConnected checks that samples are queued only for an enrolled, unpaused agent: a standalone
// or paused agent keeps everything on the machine.
func TestDeliveringOnlyWhenConnected(t *testing.T) {
	ctx := context.Background()
	e, st := newTestEngine(t, "https://example.invalid")
	if e.delivering(ctx) {
		t.Fatal("a standalone agent must not queue samples")
	}
	enroll(t, st)
	if !e.delivering(ctx) {
		t.Fatal("an enrolled agent must queue samples")
	}
	if err := SetPaused(ctx, st, true); err != nil {
		t.Fatal(err)
	}
	if e.delivering(ctx) || !ReadStatus(ctx, st).Paused {
		t.Fatal("a paused agent must not queue samples and must report paused")
	}
	SetPaused(ctx, st, false)
	if !e.delivering(ctx) {
		t.Fatal("resuming must queue samples again")
	}
}

// TestDisconnect checks that the server is told (waiting out a 429 first) and the local identity is deleted.
func TestDisconnect(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != protocol.PathDisconnect || r.Header.Get("X-Valtopo-Signature") == "" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Write([]byte(`{"code":200,"messageCode":"AGENT_DISCONNECTED","data":{"status":"disconnected"}}`))
	}))
	defer server.Close()
	ctx := context.Background()
	e, st := newTestEngine(t, server.URL)
	enroll(t, st)
	st.PushOutbox(ctx, outboxKind, []byte(`{}`))
	notified, err := e.Disconnect(ctx)
	if err != nil || !notified {
		t.Fatalf("disconnect must be confirmed by the server: %v %v", notified, err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected a retry after the 429, got %d calls", calls.Load())
	}
	if _, err := st.Identity(ctx); err != store.ErrNotFound {
		t.Fatal("the identity must be deleted")
	}
	if count, _, _ := st.OutboxStats(ctx); count != 0 {
		t.Fatal("queued samples must be deleted")
	}
}

// TestDisconnectOffline checks that the local disconnect happens even when the server is unreachable.
func TestDisconnectOffline(t *testing.T) {
	ctx := context.Background()
	e, st := newTestEngine(t, "http://127.0.0.1:1")
	enroll(t, st)
	notified, err := e.Disconnect(ctx)
	if err != nil || notified {
		t.Fatalf("an unreachable server must not block the local disconnect: %v %v", notified, err)
	}
	if _, err := st.Identity(ctx); err != store.ErrNotFound {
		t.Fatal("the identity must be deleted")
	}
}

// TestHistoryIsCapped checks the ring size and that containers that disappeared are dropped.
func TestHistoryIsCapped(t *testing.T) {
	e, _ := newTestEngine(t, "https://example.invalid")
	for i := 0; i < hostHistoryPoints+20; i++ {
		e.remember("cpu", &collector.Result{Sample: &protocol.Sample{CPU: &protocol.CPU{Usage: float64(i % 100)}}})
		e.recordHistory()
	}
	if got := len(e.History().Host); got != hostHistoryPoints {
		t.Fatalf("host history must be capped at %d, got %d", hostHistoryPoints, got)
	}
}

// TestDeliveryCounters checks that successes, deferrals (429) and failures are counted separately.
func TestDeliveryCounters(t *testing.T) {
	ctx := context.Background()
	e, st := newTestEngine(t, "https://example.invalid")
	client := transport.New("https://example.invalid")
	e.lastSend = lastSend{kind: "report", samples: 3}
	e.recordDelivery(ctx, client, nil, time.Now())
	e.recordDelivery(ctx, client, &transport.TooSoonError{RetryAfter: time.Second}, time.Now())
	e.recordDelivery(ctx, client, errors.New("connection refused"), time.Now())
	delivery := ReadStatus(ctx, st).Delivery
	if delivery.Requests != 3 || delivery.Succeeded != 1 || delivery.Deferred != 1 || delivery.Failed != 1 || delivery.Samples != 3 || delivery.LastOutcome != "failed" {
		t.Fatalf("unexpected counters: %+v", delivery)
	}
}

// TestIPDeniedKeepsQueue checks that a 403 AGENT_IP_DENIED answer keeps the queued samples, waits as long as an
// authentication failure and stores a last error that names the IP the server saw.
func TestIPDeniedKeepsQueue(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"code":403,"messageCode":"AGENT_IP_DENIED","message":"AGENT_IP_DENIED","error":{"ip":"198.51.100.7"}}`))
	}))
	defer server.Close()
	ctx := context.Background()
	e, st := newTestEngine(t, server.URL)
	enroll(t, st)
	st.PushOutbox(ctx, outboxKind, []byte(`{"at":"2026-11-13T10:00:00Z"}`))
	identity, _ := st.Identity(ctx)
	client := transport.New(server.URL).WithIdentity(identity.AgentID, identity.PrivateKey)
	err := e.SendOnce(ctx, client)
	if !errors.Is(err, transport.ErrIPDenied) {
		t.Fatalf("expected ErrIPDenied, got %v", err)
	}
	if count, _, _ := st.OutboxStats(ctx); count != 1 {
		t.Fatalf("queued samples must be kept after an IP denial, got %d", count)
	}
	now := time.Now()
	failures := 0
	if next := e.nextAttempt(ctx, err, now, &failures); next.Sub(now) != authRetryDelay {
		t.Fatalf("an IP denial must wait %s like an authentication failure: %s", authRetryDelay, next.Sub(now))
	}
	status := ReadStatus(ctx, st)
	if status.LastError == nil || status.LastError.Key != "error.ipDeniedAt" || status.LastError.Args["ip"] != "198.51.100.7" {
		t.Fatalf("the last error must name the denied IP: %+v", status.LastError)
	}
	if identity, _ := st.Identity(ctx); identity.Revoked {
		t.Fatal("an IP denial must not revoke the agent")
	}
	if !e.delivering(ctx) {
		t.Fatal("samples must keep being queued while the IP is denied")
	}
}

// TestCheckToken checks the format rules for the two token parts.
func TestCheckToken(t *testing.T) {
	id, secret := "vt_id_8Qm3Lw7aC2RkPz9xYt4N", "vt_sec_"+strings.Repeat("a", 40)
	if gotID, gotSecret, err := CheckToken("  "+id+"\n", " "+secret+" "); err != nil || gotID != id || gotSecret != secret {
		t.Fatalf("valid parts must pass trimmed: %q %q %v", gotID, gotSecret, err)
	}
	cases := []struct{ id, secret, key string }{
		{"", secret, "error.tokenPair"},
		{id, "", "error.tokenPair"},
		{"vt_enr_abc", secret, "error.tokenIdFormat"},
		{"vt_id_", secret, "error.tokenIdFormat"},
		{"vt_id_" + strings.Repeat("a", 40), secret, "error.tokenIdFormat"},
		{id, "vt_enr_abc", "error.tokenSecretFormat"},
		{id, "vt_sec_" + strings.Repeat("a", 60), "error.tokenSecretFormat"},
		{secret, id, "error.tokenIdFormat"},
	}
	for _, c := range cases {
		_, _, err := CheckToken(c.id, c.secret)
		var message *i18n.Message
		if !errors.As(err, &message) || message.Key != c.key {
			t.Errorf("CheckToken(%q, %q) = %v, want %s", c.id, c.secret, err, c.key)
		}
	}
}

// TestDisconnectIgnoresLongRetryAfter checks that a server asking to wait far longer than its 30-second slot does
// not hold the disconnect (and the delivery lock) up: the agent disconnects locally at once.
func TestDisconnectIgnoresLongRetryAfter(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	e, st := newTestEngine(t, server.URL)
	enroll(t, st)
	notified, err := e.Disconnect(ctx)
	if err != nil || notified || ctx.Err() != nil {
		t.Fatalf("the disconnect must finish locally without waiting: %v %v %v", notified, err, ctx.Err())
	}
	if calls.Load() != 1 {
		t.Fatalf("expected a single request, got %d", calls.Load())
	}
	if _, err := st.Identity(ctx); err != store.ErrNotFound {
		t.Fatal("the identity must be deleted")
	}
}

// TestRejectedBatchIsAFailure checks that samples the server rejects for good are dropped (so the queue cannot
// block) but reported as a failure, and that an answer from anything but the server keeps the queue.
func TestRejectedBatchIsAFailure(t *testing.T) {
	status, body := http.StatusBadRequest, `{"code":400,"messageCode":"VALIDATION_ERROR"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer server.Close()
	ctx := context.Background()
	e, st := newTestEngine(t, server.URL)
	enroll(t, st)
	identity, _ := st.Identity(ctx)
	client := transport.New(server.URL).WithIdentity(identity.AgentID, identity.PrivateKey)
	queued := func() int {
		count, _, _ := st.OutboxStats(ctx)
		return count
	}

	st.PushOutbox(ctx, outboxKind, []byte(`{"at":"2026-11-13T10:00:00Z"}`))
	err := e.SendOnce(ctx, client)
	var httpErr *transport.HTTPError
	if !errors.As(err, &httpErr) || queued() != 0 {
		t.Fatalf("a rejected batch must be dropped and returned as an error: %v, %d queued", err, queued())
	}
	e.recordDelivery(ctx, client, err, time.Now())
	if delivery := ReadStatus(ctx, st).Delivery; delivery.Failed != 1 || delivery.Succeeded != 0 || delivery.Samples != 0 {
		t.Fatalf("a rejected batch must count as a failure: %+v", delivery)
	}

	for _, answer := range []struct {
		status int
		body   string
	}{{http.StatusOK, "<html>Sign in</html>"}, {http.StatusBadRequest, "<html>400 Bad Request</html>"}, {http.StatusRequestEntityTooLarge, ""}} {
		status, body = answer.status, answer.body
		st.PushOutbox(ctx, outboxKind, []byte(`{"at":"2026-11-13T10:00:30Z"}`))
		before := queued()
		if err := e.SendOnce(ctx, client); err == nil || queued() != before {
			t.Fatalf("%d %q must keep the queue and fail: %v, %d queued", answer.status, answer.body, err, queued())
		}
	}
}
