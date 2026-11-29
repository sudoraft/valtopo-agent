package collector

import (
	"context"
	"fmt"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

const (
	// maxContainers is the largest number of containers reported; maxStats the largest number whose resource
	// usage is read (one API call each).
	maxContainers = 500
	maxStats      = 100
)

func (*containersCollector) ID() string                     { return "containers" }
func (*containersCollector) Kind() Kind                     { return KindMetric }
func (*containersCollector) DefaultEnabled() bool           { return true }
func (*containersCollector) DefaultInterval() time.Duration { return 60 * time.Second }

func (*containersCollector) Hint() string {
	switch runtime.GOOS {
	case "linux":
		return "sudo usermod -aG docker valtopo-agent && sudo systemctl restart valtopo-agent"
	default:
		return ""
	}
}

func (c *containersCollector) Collect(ctx context.Context, _ *Env, out *Result) error {
	containers, err := c.list(ctx)
	if err != nil {
		return err
	}
	// Running containers first, then by name: the report and the UI show what matters at the top.
	sort.SliceStable(containers, func(i, j int) bool {
		if (containers[i].State == "running") != (containers[j].State == "running") {
			return containers[i].State == "running"
		}
		return containers[i].Name < containers[j].Name
	})
	if len(containers) > maxContainers {
		containers = containers[:maxContainers]
	}
	out.Sample.Containers = containers
	return nil
}

// dockerContainer holds the fields used from the Docker Engine API (GET /containers/json).
type dockerContainer struct {
	ID      string            `json:"Id"`
	Names   []string          `json:"Names"`
	Image   string            `json:"Image"`
	State   string            `json:"State"`
	Status  string            `json:"Status"`
	Created int64             `json:"Created"`
	Labels  map[string]string `json:"Labels"`
	Ports   []struct {
		IP          string `json:"IP"`
		PrivatePort int    `json:"PrivatePort"`
		PublicPort  int    `json:"PublicPort"`
		Type        string `json:"Type"`
	} `json:"Ports"`
	NetworkSettings struct {
		Networks map[string]struct{} `json:"Networks"`
	} `json:"NetworkSettings"`
}

// toProtocol converts a Docker entry into the protocol type (name without the leading "/").
func (c dockerContainer) toProtocol() protocol.Container {
	name := ""
	if len(c.Names) > 0 {
		name = strings.TrimPrefix(c.Names[0], "/")
	}
	item := protocol.Container{
		Name: truncate(name, 256), Image: truncate(c.Image, 512), State: truncate(c.State, 40), Status: truncate(c.Status, 200),
		Health: healthOf(c.Status), CreatedAt: c.Created,
		Project: truncate(c.Labels["com.docker.compose.project"], 128), Service: truncate(c.Labels["com.docker.compose.service"], 128),
	}
	if len(c.ID) >= 12 {
		item.ID = c.ID[:12]
	}
	seen := map[string]bool{}
	for _, port := range c.Ports {
		text := fmt.Sprintf("%d/%s", port.PrivatePort, port.Type)
		if port.PublicPort > 0 {
			host := port.IP
			if host == "" || host == "0.0.0.0" || host == "::" {
				host = "*"
			}
			text = fmt.Sprintf("%s:%d→%d/%s", host, port.PublicPort, port.PrivatePort, port.Type)
		}
		if !seen[text] && len(item.Ports) < 32 {
			seen[text] = true
			item.Ports = append(item.Ports, truncate(text, 100))
		}
	}
	for network := range c.NetworkSettings.Networks {
		if len(item.Networks) < 16 {
			item.Networks = append(item.Networks, truncate(network, 128))
		}
	}
	sort.Strings(item.Networks)
	return item
}

// healthOf extracts the health check result from Docker's status text ("Up 2 days (healthy)").
func healthOf(status string) string {
	switch {
	case strings.Contains(status, "(unhealthy)"):
		return "unhealthy"
	case strings.Contains(status, "(healthy)"):
		return "healthy"
	case strings.Contains(status, "(health: starting)"):
		return "starting"
	default:
		return ""
	}
}
