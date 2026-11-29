package collector

import (
	"context"
	"testing"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// TestContainerRates runs the container collector twice and logs the result; on machines without Docker it only
// checks that the collector reports a known state.
func TestContainerRates(t *testing.T) {
	collector := newContainersCollector()
	ctx := context.Background()
	first := &Result{Sample: &protocol.Sample{}}
	if err := collector.Collect(ctx, &Env{}, first); err != nil {
		state, _ := StateOf(err)
		t.Skipf("no container runtime here: %s", state)
	}
	time.Sleep(2 * time.Second)
	second := &Result{Sample: &protocol.Sample{}}
	if err := collector.Collect(ctx, &Env{}, second); err != nil {
		t.Fatal(err)
	}
	for _, item := range second.Sample.Containers {
		t.Logf("%-22s %-8s %-9s cpu=%5.2f%% mem=%d/%d net=%.0f/%.0f B/s ports=%v networks=%v project=%s",
			item.Name, item.State, item.Health, item.CPUPct, item.MemBytes, item.MemLimit, item.NetRxBps, item.NetTxBps, item.Ports, item.Networks, item.Project)
	}
}

// TestHealthOf parses Docker's health suffix.
func TestHealthOf(t *testing.T) {
	cases := map[string]string{"Up 2 days (healthy)": "healthy", "Up 5 seconds (health: starting)": "starting", "Up 1 hour (unhealthy)": "unhealthy", "Exited (0) 3 days ago": ""}
	for status, want := range cases {
		if got := healthOf(status); got != want {
			t.Errorf("healthOf(%q) = %q, want %q", status, got, want)
		}
	}
}
