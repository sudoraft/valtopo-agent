package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// TestStoreRoundTrip checks that identity, outbox and settings can be written and read back.
func TestStoreRoundTrip(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "agent.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Identity(ctx); err != ErrNotFound {
		t.Fatalf("an empty database must have no identity: %v", err)
	}
	if err := s.SaveIdentity(ctx, &Identity{AgentID: "a", EnvironmentID: "e", PrivateKey: []byte{1, 2, 3}, PublicKey: "p", Server: "https://x"}); err != nil {
		t.Fatal(err)
	}
	identity, err := s.Identity(ctx)
	if err != nil || identity.AgentID != "a" || len(identity.PrivateKey) != 3 {
		t.Fatalf("identity not read back: %+v %v", identity, err)
	}
	for i := 0; i < 5; i++ {
		if err := s.PushOutbox(ctx, "sample", []byte(`{"x":1}`)); err != nil {
			t.Fatal(err)
		}
	}
	items, err := s.PeekOutbox(ctx, "sample", 3, 1<<20)
	if err != nil || len(items) != 3 {
		t.Fatalf("outbox not read back: %d %v", len(items), err)
	}
	if err := s.DeleteOutbox(ctx, []int64{items[0].ID}); err != nil {
		t.Fatal(err)
	}
	if count, _, _ := s.OutboxStats(ctx); count != 4 {
		t.Fatalf("expected 4 records after delete: %d", count)
	}
	if _, err := s.PruneOutbox(ctx, time.Hour, 10); err != nil {
		t.Fatal(err)
	}
	if count, _, _ := s.OutboxStats(ctx); count != 0 {
		t.Fatalf("records over the size limit should be pruned: %d", count)
	}
	if err := s.SetSetting(ctx, "k", "v"); err != nil || s.Setting(ctx, "k", "") != "v" {
		t.Fatal("setting not read back")
	}
}
