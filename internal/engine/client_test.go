package engine

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/collector"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
	"github.com/sudoraft/valtopo-agent/internal/store"
	"github.com/sudoraft/valtopo-agent/internal/transport"
)

// TestClientCacheFollowsNewKey checks that the delivery loop's client is replaced when the agent enrolls again
// under the same agent ID with a new key pair (the server keeps the ID on re-enrollment).
func TestClientCacheFollowsNewKey(t *testing.T) {
	var current atomic.Value
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		signature, _ := base64.StdEncoding.DecodeString(r.Header.Get("X-Valtopo-Signature"))
		payload := transport.SignaturePayload(r.Method, r.URL.Path, r.Header.Get("X-Valtopo-Timestamp"), raw)
		if !ed25519.Verify(current.Load().(ed25519.PublicKey), payload, signature) {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"code":401,"messageCode":"AGENT_UNAUTHORIZED","message":"AGENT_UNAUTHORIZED"}`))
			return
		}
		w.Write([]byte(`{"code":200,"messageCode":"AGENT_REPORT_ACCEPTED","data":{"accepted":0,"nextRequestSec":30}}`))
	}))
	defer backend.Close()

	identity := func(at time.Time) *store.Identity {
		public, private, _ := ed25519.GenerateKey(rand.Reader)
		current.Store(public)
		encoded, _ := transport.EncodePublicKey(public)
		return &store.Identity{AgentID: "agent-1", PrivateKey: private, PublicKey: encoded, EnrolledAt: at}
	}
	cache := clientCache{}
	first := identity(time.Now())
	client := cache.forIdentity(backend.URL, first)
	if _, err := client.Report(context.Background(), protocol.ReportRequest{}); err != nil {
		t.Fatalf("first identity: %v", err)
	}
	if cache.forIdentity(backend.URL, first) != client {
		t.Fatal("the same identity must reuse its client")
	}
	second := identity(time.Now().Add(time.Minute))
	client = cache.forIdentity(backend.URL, second)
	if _, err := client.Report(context.Background(), protocol.ReportRequest{}); err != nil {
		t.Fatalf("after re-enrollment under the same agent ID the new key must sign: %v", err)
	}
}

// blockingPackages is an inventory collector that waits for release before returning its list.
type blockingPackages struct {
	started chan struct{}
	release chan struct{}
	items   map[string]string
}

func (blockingPackages) ID() string                     { return "packages" }
func (blockingPackages) Kind() collector.Kind           { return collector.KindInventory }
func (blockingPackages) DefaultEnabled() bool           { return true }
func (blockingPackages) DefaultInterval() time.Duration { return 6 * time.Hour }
func (blockingPackages) Hint() string                   { return "" }

func (b *blockingPackages) Collect(_ context.Context, env *collector.Env, out *collector.Result) error {
	if b.started != nil {
		close(b.started)
		b.started = nil
		<-b.release
	}
	items := map[string]string{}
	for name, version := range b.items {
		excluded := false
		for _, pattern := range env.Filters.Packages {
			excluded = excluded || pattern == name
		}
		if !excluded {
			items[name] = version
		}
	}
	out.Packages = &collector.PackageList{Manager: "test", Items: items}
	return nil
}

// TestInventoryRunBeforeFilterChange checks that an inventory run that started before the package patterns changed
// cannot store its (unfiltered) list after the change.
func TestInventoryRunBeforeFilterChange(t *testing.T) {
	ctx := context.Background()
	e, _ := newTestEngine(t, "https://example.invalid")
	packages := &blockingPackages{started: make(chan struct{}), release: make(chan struct{}), items: map[string]string{"secret": "1", "public": "2"}}
	e.Collectors = []collector.Collector{packages}
	started := packages.started

	done := make(chan struct{})
	go func() {
		e.CollectInventory(ctx, true)
		close(done)
	}()
	<-started
	if err := e.SetFilters(ctx, collector.Filters{Packages: []string{"secret"}}); err != nil {
		t.Fatal(err)
	}
	forced := make(chan struct{})
	go func() {
		e.CollectInventory(ctx, true)
		close(forced)
	}()
	close(packages.release)
	<-done
	<-forced
	list := e.Packages(ctx)
	if list == nil || list.Items["secret"] != "" || list.Items["public"] != "2" {
		t.Fatalf("the filtered list must win: %+v", list)
	}

	// The stale run on its own must not store anything either.
	e2, _ := newTestEngine(t, "https://example.invalid")
	packages = &blockingPackages{started: make(chan struct{}), release: make(chan struct{}), items: map[string]string{"secret": "1"}}
	e2.Collectors = []collector.Collector{packages}
	started = packages.started
	done = make(chan struct{})
	go func() {
		e2.CollectInventory(ctx, true)
		close(done)
	}()
	<-started
	if err := e2.SetFilters(ctx, collector.Filters{Packages: []string{"secret"}}); err != nil {
		t.Fatal(err)
	}
	close(packages.release)
	<-done
	if list := e2.Packages(ctx); list != nil {
		t.Fatalf("a run that started before the filter change must not store its list: %+v", list)
	}
}
