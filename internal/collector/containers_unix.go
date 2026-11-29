//go:build !windows

package collector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/paths"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// containersCollector collects Docker or Podman containers with their state, health, ports, networks, compose
// project and resource usage. It keeps the previous counters of every container to compute rates.
type containersCollector struct {
	mu       sync.Mutex
	previous map[string]containerCounters
}

// containerCounters are a container's cumulative counters at one reading.
type containerCounters struct {
	at          time.Time
	cpuTotal    uint64
	systemTotal uint64
	rx, tx      uint64
	read, write uint64
}

// Largest answers read from the socket: the container list, and one container's resource usage (a few kilobytes
// in practice; up to twelve are read at the same time).
const (
	maxListBody  = 16 << 20
	maxStatsBody = 1 << 20
)

// newContainersCollector creates the container collector.
func newContainersCollector() *containersCollector {
	return &containersCollector{previous: map[string]containerCounters{}}
}

// list reads containers from the Docker Engine API over its Unix socket (Podman serves the same API) and the
// resource usage of running ones from GET /containers/{id}/stats. The socket is only ever read: the agent never
// starts, stops or changes containers.
func (c *containersCollector) list(ctx context.Context) ([]protocol.Container, error) {
	socket := ""
	for _, candidate := range socketCandidates() {
		if _, err := os.Stat(candidate); err == nil {
			socket = candidate
			break
		}
	}
	if socket == "" {
		return nil, Unsupported("reason.noDockerSocket")
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	// The daemon never closes an idle connection, so the ones this collection opened are closed here.
	defer transport.CloseIdleConnections()
	client := &http.Client{Timeout: 10 * time.Second, Transport: transport}
	var raw []dockerContainer
	if err := dockerGet(ctx, client, "/containers/json?all=1", maxListBody, &raw); err != nil {
		if errors.Is(err, fs.ErrPermission) || IsPermissionError(err) {
			return nil, Denied("reason.socketDenied", "socket", socket)
		}
		return nil, err
	}
	containers := make([]protocol.Container, len(raw))
	for i, item := range raw {
		containers[i] = item.toProtocol()
	}
	c.readStats(ctx, client, raw, containers)
	return containers, nil
}

// dockerStats holds the fields used from GET /containers/{id}/stats.
type dockerStats struct {
	CPUStats struct {
		CPUUsage struct {
			TotalUsage uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		SystemUsage uint64 `json:"system_cpu_usage"`
		OnlineCPUs  int    `json:"online_cpus"`
	} `json:"cpu_stats"`
	MemoryStats struct {
		Usage uint64            `json:"usage"`
		Limit uint64            `json:"limit"`
		Stats map[string]uint64 `json:"stats"`
	} `json:"memory_stats"`
	Networks map[string]struct {
		RxBytes uint64 `json:"rx_bytes"`
		TxBytes uint64 `json:"tx_bytes"`
	} `json:"networks"`
	BlkioStats struct {
		IOServiceBytesRecursive []struct {
			Op    string `json:"op"`
			Value uint64 `json:"value"`
		} `json:"io_service_bytes_recursive"`
	} `json:"blkio_stats"`
	PidsStats struct {
		Current int `json:"current"`
	} `json:"pids_stats"`
}

// readStats fills resource usage for running containers, twelve requests at a time. one-shot=true returns at once
// instead of waiting for a second reading; rates are computed against the previous collection instead. Older Docker
// versions ignore one-shot and take a second or two per container, so the concurrency must cover the 100 reads
// within the collection timeout.
func (c *containersCollector) readStats(ctx context.Context, client *http.Client, raw []dockerContainer, containers []protocol.Container) {
	now := time.Now()
	c.mu.Lock()
	before := c.previous
	c.mu.Unlock()
	current := map[string]containerCounters{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, 12)
	reads := 0
	for i := range raw {
		if raw[i].State != "running" || reads >= maxStats || !isContainerID(raw[i].ID) {
			continue
		}
		reads++
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			statsCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			var stats dockerStats
			if dockerGet(statsCtx, client, "/containers/"+raw[i].ID+"/stats?stream=false&one-shot=true", maxStatsBody, &stats) != nil {
				return
			}
			counters := containerCounters{at: now, cpuTotal: stats.CPUStats.CPUUsage.TotalUsage, systemTotal: stats.CPUStats.SystemUsage}
			for _, network := range stats.Networks {
				counters.rx += network.RxBytes
				counters.tx += network.TxBytes
			}
			for _, entry := range stats.BlkioStats.IOServiceBytesRecursive {
				switch strings.ToLower(entry.Op) {
				case "read":
					counters.read += entry.Value
				case "write":
					counters.write += entry.Value
				}
			}
			item := &containers[i]
			// Page cache is not memory the container needs; "docker stats" subtracts it the same way.
			used := stats.MemoryStats.Usage
			for _, cache := range []string{"inactive_file", "total_inactive_file", "cache"} {
				if value, ok := stats.MemoryStats.Stats[cache]; ok && value < used {
					used -= value
					break
				}
			}
			item.MemBytes, item.MemLimit, item.Pids = used, stats.MemoryStats.Limit, stats.PidsStats.Current
			mu.Lock()
			current[raw[i].ID] = counters
			mu.Unlock()
			if previous, ok := before[raw[i].ID]; ok {
				elapsed := now.Sub(previous.at)
				item.CPUPct = cpuPercent(previous, counters, stats.CPUStats.OnlineCPUs, elapsed)
				item.NetRxBps, item.NetTxBps = rate(previous.rx, counters.rx, elapsed), rate(previous.tx, counters.tx, elapsed)
				item.BlockReadBps, item.BlockWriteBps = rate(previous.read, counters.read, elapsed), rate(previous.write, counters.write, elapsed)
			}
		}(i)
	}
	wg.Wait()
	c.mu.Lock()
	c.previous = current
	c.mu.Unlock()
}

// cpuPercent is the container's CPU usage between two readings, like "docker stats": the share of the host's CPU
// time, multiplied by the number of CPUs (so a container using two full cores shows 200%).
func cpuPercent(previous, current containerCounters, cpus int, elapsed time.Duration) float64 {
	if current.cpuTotal < previous.cpuTotal {
		return 0
	}
	used := float64(current.cpuTotal - previous.cpuTotal)
	if current.systemTotal > previous.systemTotal && cpus > 0 {
		return round(used / float64(current.systemTotal-previous.systemTotal) * float64(cpus) * 100)
	}
	if elapsed > 0 {
		return round(used / float64(elapsed.Nanoseconds()) * 100)
	}
	return 0
}

// isContainerID reports whether id looks like a container ID (hexadecimal). The ID becomes part of a request
// path, and the socket that supplied it may belong to an unprivileged user (rootless Podman, Docker Desktop).
func isContainerID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, char := range id {
		if !strings.ContainsRune("0123456789abcdef", char) {
			return false
		}
	}
	return true
}

// dockerGet sends a GET to the Docker API and decodes the JSON answer, reading at most limit bytes of it.
func dockerGet(ctx context.Context, client *http.Client, path string, limit int64, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker"+path, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("docker API: %s", response.Status)
	}
	return json.NewDecoder(io.LimitReader(response.Body, limit)).Decode(target)
}

// socketCandidates are the sockets to try: DOCKER_HOST, Docker, Podman (rootful and rootless).
func socketCandidates() []string {
	candidates := []string{}
	if host := os.Getenv("DOCKER_HOST"); strings.HasPrefix(host, "unix://") {
		candidates = append(candidates, strings.TrimPrefix(host, "unix://"))
	}
	candidates = append(candidates, paths.HostPath("/var/run/docker.sock"), paths.HostPath("/run/podman/podman.sock"))
	if runtime := os.Getenv("XDG_RUNTIME_DIR"); runtime != "" {
		candidates = append(candidates, runtime+"/podman/podman.sock")
	}
	// The Docker Desktop (macOS) socket lives in the user's home directory.
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, home+"/.docker/run/docker.sock")
	}
	return candidates
}
