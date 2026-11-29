package collector

import (
	"strings"
	"testing"
)

// TestParseJobs reads a "launchctl list" table with short, empty and oversized lines mixed in.
func TestParseJobs(t *testing.T) {
	output := "PID\tStatus\tLabel\n" +
		"512\t0\tcom.example.web\n" +
		"-\t78\tcom.example.broken\n" +
		"-\t0\tcom.example.idle\n" +
		"77\t0\tcom.apple.Finder\n" +
		"-\n\n\t\t\n- -\n" +
		"12\t-9\t" + strings.Repeat("n", 5000) + "\n"
	got := parseJobs(output)
	if len(got) != 3 || got[0].Name != "com.example.web" || got[0].State != "running" || got[1].State != "failed" {
		t.Fatalf("unexpected result: %+v", got)
	}
	if len(got[2].Name) != 256 {
		t.Fatalf("a long label must be cut: %d", len(got[2].Name))
	}
	if len(parseJobs("")) != 0 || len(parseJobs("\x00\xff")) != 0 {
		t.Fatal("empty or binary output must give no services")
	}
}
