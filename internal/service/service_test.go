package service

import (
	"os"
	"strings"
	"testing"
)

// directives returns the non-empty, non-comment lines of a systemd unit.
func directives(unit string) []string {
	lines := []string{}
	for _, line := range strings.Split(unit, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	return lines
}

// TestSystemdUnitMatchesPackaging keeps the unit that "valtopo-agent install" writes and the one in packaging/ (for
// manual installation and review) identical, apart from the template placeholders.
func TestSystemdUnitMatchesPackaging(t *testing.T) {
	packaged, err := os.ReadFile("../../packaging/systemd/valtopo-agent.service")
	if err != nil {
		t.Fatal(err)
	}
	rendered := strings.NewReplacer(
		"{{Description}}", "Valtopo monitoring agent (open source, outbound-only)",
		"{{Path | cmdEscape}}", "/usr/local/bin/valtopo-agent",
		"{{range Arguments}} {{. | cmd}}{{end}}", " run",
		"{{if UserName}}User={{UserName}}\nGroup={{UserName}}\n{{end}}", "User=valtopo-agent\nGroup=valtopo-agent\n",
	).Replace(systemdUnit)
	if strings.Contains(rendered, "{{") {
		t.Fatalf("unrendered placeholder left in the unit:\n%s", rendered)
	}
	got, want := directives(rendered), directives(string(packaged))
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("internal/service and packaging/systemd units differ\nservice.go:\n%s\n\npackaging:\n%s",
			strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestSystemdUnitHardening guards the sandbox settings against accidental removal.
func TestSystemdUnitHardening(t *testing.T) {
	for _, directive := range []string{
		"NoNewPrivileges=yes",
		"ProtectSystem=strict",
		"SystemCallFilter=@system-service",
		"SystemCallErrorNumber=EPERM",
		"MemoryDenyWriteExecute=yes",
		"LimitNOFILE=8192",
		"CapabilityBoundingSet=CAP_SYS_PTRACE CAP_DAC_READ_SEARCH CAP_SYS_RAWIO",
		"AmbientCapabilities=",
	} {
		found := false
		for _, line := range directives(systemdUnit) {
			if line == directive {
				found = true
			}
		}
		if !found {
			t.Errorf("unit lacks %q", directive)
		}
	}
	// These would break the SMART and disk collectors (see the comment on systemdUnit).
	for _, forbidden := range []string{"PrivateDevices=", "DevicePolicy=", "ProtectProc="} {
		if strings.Contains(systemdUnit, forbidden) {
			t.Errorf("unit must not set %s", forbidden)
		}
	}
}
