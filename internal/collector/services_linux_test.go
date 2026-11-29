package collector

import (
	"strings"
	"testing"
)

// TestParseUnits reads a "systemctl list-units" table with short, empty and oversized lines mixed in.
func TestParseUnits(t *testing.T) {
	output := "nginx.service loaded active running A high performance web server\n" +
		"backup.service loaded failed failed Nightly backup\n" +
		"flaky.service loaded activating auto-restart Keeps crashing\n" +
		"old.service loaded inactive dead Old thing\n" +
		"gone.service not-found inactive dead gone.service\n" +
		"\n   \nloaded\nx.service loaded\n\x00\xff\n" +
		strings.Repeat("n", 5000) + ".service loaded active exited x\n"
	got := parseUnits(output)
	if len(got) != 4 || got[0].Name != "nginx" || got[0].State != "running" || got[1].State != "failed" || got[2].State != "failed" {
		t.Fatalf("unexpected result: %+v", got)
	}
	if len(got[3].Name) != 256 {
		t.Fatalf("a long unit name must be cut: %d", len(got[3].Name))
	}
}
