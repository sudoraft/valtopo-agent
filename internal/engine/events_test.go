package engine

import (
	"context"
	"testing"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/collector"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// kinds returns the kinds of all stored events, oldest first.
func kinds(t *testing.T, e *Engine) []string {
	t.Helper()
	events, err := e.Store.Events(context.Background(), 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	result := []string{}
	for i := len(events) - 1; i >= 0; i-- {
		result = append(result, events[i].Kind)
	}
	return result
}

// set replaces the latest view as if the collectors had just run.
func set(e *Engine, sample protocol.Sample, sockets *collector.Sockets) {
	now := time.Now()
	e.latest.Sample, e.latest.Sockets = sample, sockets
	for _, id := range []string{"containers", "services", "disk", "connections"} {
		e.latest.CollectedAt[id] = now
	}
}

// TestWatcher checks that the first observation is a baseline and that later changes become events.
func TestWatcher(t *testing.T) {
	e, _ := newTestEngine(t, "https://example.invalid")
	e.Thresholds = Thresholds{CPU: 90, Memory: 90, Disk: 90}
	ctx := context.Background()
	listeners := []collector.Listener{{Proto: "tcp", Address: "127.0.0.1", Port: 5432, Process: "postgres", Scope: "loopback"}}
	set(e, protocol.Sample{
		Containers: []protocol.Container{{Name: "web", State: "running"}, {Name: "worker", State: "running"}},
		Services:   []protocol.Service{{Name: "nginx", State: "running"}},
		Disks:      []protocol.Disk{{Mount: "/", UsedPct: 50}},
	}, &collector.Sockets{Listeners: listeners})
	e.watch(ctx)
	if got := kinds(t, e); len(got) != 0 {
		t.Fatalf("baseline produced events: %v", got)
	}

	listeners = append(listeners, collector.Listener{Proto: "tcp", Address: "0.0.0.0", Port: 4444, Process: "nc", Scope: "all"})
	set(e, protocol.Sample{
		Containers: []protocol.Container{{Name: "web", State: "running", Health: "unhealthy"}, {Name: "worker", State: "exited"}},
		Services:   []protocol.Service{{Name: "nginx", State: "failed"}},
		Disks:      []protocol.Disk{{Mount: "/", UsedPct: 96}},
	}, &collector.Sockets{Listeners: listeners})
	e.watch(ctx)
	want := map[string]bool{"disk.full": true, "container.stopped": true, "container.unhealthy": true, "service.failed": true, "port.opened": true}
	got := kinds(t, e)
	for _, kind := range got {
		delete(want, kind)
	}
	if len(want) != 0 || len(got) != 5 {
		t.Fatalf("events %v, missing %v", got, want)
	}
	events, _ := e.Store.Events(ctx, 100, 0, SeverityCritical)
	if len(events) != 3 { // disk ≥ 95, unhealthy, failed service
		t.Fatalf("critical events: %d", len(events))
	}
}

// TestSustainedCPU checks that a short spike is ignored and a sustained one is reported once.
func TestSustainedCPU(t *testing.T) {
	e, _ := newTestEngine(t, "https://example.invalid")
	e.Thresholds = Thresholds{CPU: 90}
	ctx := context.Background()
	at := time.Now()
	feed := func(values ...float64) {
		for _, value := range values {
			at = at.Add(30 * time.Second)
			e.latest.Sample.CPU, e.latest.CollectedAt["cpu"] = &protocol.CPU{Usage: value}, at
			e.watch(ctx)
		}
	}
	// One reading seen by several watch passes (a long CPU interval) counts once.
	feed(95)
	e.watch(ctx)
	e.watch(ctx)
	if got := kinds(t, e); len(got) != 0 {
		t.Fatalf("a single reading made events: %v", got)
	}
	feed(40, 95, 95, 95, 96, 97)
	if got := kinds(t, e); len(got) != 1 || got[0] != "cpu.high" {
		t.Fatalf("events: %v", got)
	}
	feed(50, 50, 50)
	if got := kinds(t, e); len(got) != 2 || got[1] != "cpu.normal" {
		t.Fatalf("events: %v", got)
	}
}

// TestLatestKeepsSockets makes sure the local-only connection data reaches the UI through LatestSample.
func TestLatestKeepsSockets(t *testing.T) {
	e, _ := newTestEngine(t, "https://example.invalid")
	e.remember("connections", &collector.Result{Sample: &protocol.Sample{}, Sockets: &collector.Sockets{Total: 3}})
	if latest := e.LatestSample(); latest.Sockets == nil || latest.Sockets.Total != 3 {
		t.Fatalf("sockets lost: %+v", latest.Sockets)
	}
	ctx := context.Background()
	e.Store.SetCollectorState(ctx, "connections", collector.StateOK, nil)
	e.Store.SetCollectorState(ctx, "cpu", collector.StateOK, nil)
	states := e.CollectorStates(ctx)
	if len(states) != 1 || states[0].ID != "cpu" {
		t.Fatalf("local collectors must never be reported to the server: %+v", states)
	}
}
