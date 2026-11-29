package engine

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/protocol"
	"github.com/sudoraft/valtopo-agent/internal/store"
	"github.com/sudoraft/valtopo-agent/internal/transport"
)

// TestBackoffNeverBelowInterval checks that the wait after failures is never below 30 s nor above 5 min (+20%).
func TestBackoffNeverBelowInterval(t *testing.T) {
	for failures := 1; failures <= 20; failures++ {
		delay := backoff(failures)
		if delay < protocol.MinRequestInterval || delay > maxBackoff+maxBackoff/5 {
			t.Fatalf("wait after %d failures out of bounds: %s", failures, delay)
		}
	}
}

// TestNextAttempt checks the timing of the next request: at least 30 s after success, Retry-After after a 429, and
// delivery stops after a revocation.
func TestNextAttempt(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "agent.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e, err := New(ctx, st, "https://example.invalid", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	failures := 0
	if next := e.nextAttempt(ctx, nil, now, &failures); next.Sub(now) < protocol.MinRequestInterval {
		t.Fatalf("must wait at least 30 s after success: %s", next.Sub(now))
	}
	if next := e.nextAttempt(ctx, &transport.TooSoonError{RetryAfter: 17 * time.Second}, now, &failures); next.Sub(now) < 17*time.Second {
		t.Fatalf("must wait for Retry-After: %s", next.Sub(now))
	}
	if next := e.nextAttempt(ctx, errors.New("connection refused"), now, &failures); next.Sub(now) < protocol.MinRequestInterval || failures != 1 {
		t.Fatalf("must wait at least 30 s after a network error: %s", next.Sub(now))
	}
	st.SaveIdentity(ctx, &store.Identity{AgentID: "a", EnvironmentID: "e", PrivateKey: []byte{1}, PublicKey: "p", Server: "s"})
	e.nextAttempt(ctx, transport.ErrRevoked, now, &failures)
	if status := ReadStatus(ctx, st); status.LastError == nil || status.LastError.Key != "error.revoked" {
		t.Fatalf("the last error must be stored as a catalog message: %+v", status.LastError)
	}
	if identity, _ := st.Identity(ctx); !identity.Revoked {
		t.Fatal("the agent must be marked revoked after a 410")
	}
}
