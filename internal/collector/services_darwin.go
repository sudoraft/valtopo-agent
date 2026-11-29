package collector

import (
	"context"
	"strings"

	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// launchctlPath is part of macOS (system volume, protected by SIP); it is never looked up in PATH.
const launchctlPath = "/bin/launchctl"

// listServices parses "launchctl list" (PID  STATUS  LABEL). Apple's own jobs (com.apple.*) are left out: many of
// them exit with a non-zero status by design, so they would only add noise.
func listServices(ctx context.Context) ([]protocol.Service, error) {
	output, err := runTool(toolCommand(ctx, launchctlPath, "list"))
	if err != nil {
		return nil, permissionAware(err)
	}
	return parseJobs(string(output)), nil
}

// parseJobs reads the running and failed jobs from the "launchctl list" table (the first line is its header).
func parseJobs(output string) []protocol.Service {
	services := []protocol.Service{}
	for i, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if i == 0 || len(fields) < 3 {
			continue
		}
		state := "running"
		if fields[0] == "-" {
			state = "stopped"
			if fields[1] != "0" {
				state = "failed"
			}
		}
		if strings.HasPrefix(fields[2], "com.apple.") {
			continue
		}
		if state != "stopped" {
			services = append(services, protocol.Service{Name: truncate(fields[2], 256), State: state})
		}
	}
	return services
}
