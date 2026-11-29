package collector

import (
	"context"
	"testing"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// TestCollectorsDoNotPanic runs every collector on this machine; each must succeed or return a known state.
func TestCollectorsDoNotPanic(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	env := &Env{}
	for _, collector := range All() {
		result := &Result{Sample: &protocol.Sample{}}
		err := collector.Collect(ctx, env, result)
		state, reason := StateOf(err)
		detail := ""
		if reason != nil {
			detail = reason.Error()
		}
		t.Logf("%-10s %-11s %s", collector.ID(), state, detail)
	}
	if id, err := MachineID(ctx); err != nil || id == "" {
		t.Fatalf("could not read the machine ID: %v", err)
	}
}

// TestNormalizePackages checks that same-named packages are merged and privacy patterns are applied.
func TestNormalizePackages(t *testing.T) {
	got := normalizePackages([]rawPackage{
		{Name: "kernel", Version: "5.14-2"}, {Name: "kernel", Version: "5.14-1"},
		{Name: "secret-tool", Version: "1"}, {Name: "nginx", Version: "1.27"},
	}, []string{"secret-*"})
	if got["kernel"] != "5.14-1, 5.14-2" || got["nginx"] != "1.27" {
		t.Fatalf("unexpected result: %v", got)
	}
	if _, ok := got["secret-tool"]; ok {
		t.Fatal("privacy pattern was not applied")
	}
}

// TestMatchAny checks that privacy patterns match as globs.
func TestMatchAny(t *testing.T) {
	if !matchAny([]string{"/mnt/*"}, "/mnt/backup") || matchAny([]string{"/mnt/*"}, "/") {
		t.Fatal("glob matching is wrong")
	}
}

// TestStateOf checks how errors map to states and localizable reasons.
func TestStateOf(t *testing.T) {
	state, reason := StateOf(Unsupported("reason.noSmartctl"))
	if state != StateUnsupported || reason.Key != "reason.noSmartctl" {
		t.Fatalf("unexpected: %s %+v", state, reason)
	}
	state, reason = StateOf(permissionAware(errPermission{}))
	if state != StateDenied || reason.Key != "reason.permission" {
		t.Fatalf("unexpected: %s %+v", state, reason)
	}
}

// errPermission is a stand-in for an operating system access error.
type errPermission struct{}

func (errPermission) Error() string { return "open /var/run/docker.sock: permission denied" }

// TestTruncate checks the character limit on text with multi-byte and invalid characters.
func TestTruncate(t *testing.T) {
	cases := []struct {
		value string
		limit int
		want  string
	}{
		{"abc", 5, "abc"}, {"abcdef", 3, "abc"}, {"çöğüş", 2, "çö"}, {"a→b", 2, "a→"}, {"\xff\xfe\xfd", 2, "\xff\xfe"}, {"abc", 0, ""},
	}
	for _, item := range cases {
		if got := truncate(item.value, item.limit); got != item.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", item.value, item.limit, got, item.want)
		}
	}
}
