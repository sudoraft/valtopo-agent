package collector

import (
	"context"
	"errors"
	"os/exec"
	"strings"

	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// listServices parses systemctl output; querying state over D-Bus does not need root. With --plain --no-legend the
// columns are fixed: UNIT LOAD ACTIVE SUB DESCRIPTION.
func listServices(ctx context.Context) ([]protocol.Service, error) {
	systemctl := systemTool("/usr/bin/systemctl", "/bin/systemctl")
	if systemctl == "" {
		return nil, Unsupported("reason.noSystemd")
	}
	output, err := runTool(toolCommand(ctx, systemctl, "list-units", "--type=service", "--all", "--no-legend", "--plain", "--no-pager"))
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && strings.Contains(string(exitErr.Stderr), "not been booted with systemd") {
			return nil, Unsupported("reason.notBootedSystemd")
		}
		return nil, permissionAware(err)
	}
	return parseUnits(string(output)), nil
}

// parseUnits reads the running and failed services from the "systemctl list-units" table.
func parseUnits(output string) []protocol.Service {
	services := []protocol.Service{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[1] != "loaded" {
			continue
		}
		name := truncate(strings.TrimSuffix(fields[0], ".service"), 256)
		switch {
		case fields[2] == "active" || fields[3] == "failed":
			services = append(services, protocol.Service{Name: name, State: truncate(fields[3], 40)})
		case fields[3] == "auto-restart":
			// A Restart=always service that keeps crashing waits between attempts in "activating auto-restart";
			// it is failing, not gone.
			services = append(services, protocol.Service{Name: name, State: "failed"})
		}
	}
	return services
}
