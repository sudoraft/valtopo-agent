package collector

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// containersCollector collects Docker containers with their state, ports and networks. Resource usage is not read
// on Windows, so it keeps no counters.
type containersCollector struct{}

// newContainersCollector creates the container collector.
func newContainersCollector() *containersCollector {
	return &containersCollector{}
}

// list runs the read-only "docker ps" command: the Go standard library cannot dial the Docker named pipe
// (\\.\pipe\docker_engine) on Windows. Resource usage is not read on Windows.
func (c *containersCollector) list(ctx context.Context) ([]protocol.Container, error) {
	docker, untrusted := findTool("docker.exe", filepath.Join(os.Getenv("ProgramFiles"), "Docker", "Docker", "resources", "bin", "docker.exe"))
	if docker == "" && untrusted != "" {
		return nil, Denied("reason.untrustedTool", "path", untrusted)
	}
	if docker == "" {
		return nil, Unsupported("reason.noDocker")
	}
	output, err := runTool(toolCommand(ctx, docker, "ps", "-a", "--no-trunc", "--format", "{{json .}}"))
	if err != nil {
		return nil, permissionAware(err)
	}
	containers := []protocol.Container{}
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		var row struct{ ID, Names, Image, State, Status, Networks string }
		if json.Unmarshal([]byte(line), &row) == nil && row.Names != "" {
			item := dockerContainer{ID: row.ID, Names: []string{row.Names}, Image: row.Image, State: row.State, Status: row.Status}.toProtocol()
			for _, network := range strings.Split(row.Networks, ",") {
				if network != "" && len(item.Networks) < 16 {
					item.Networks = append(item.Networks, truncate(network, 128))
				}
			}
			containers = append(containers, item)
		}
	}
	return containers, nil
}
