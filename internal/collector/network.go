package collector

import (
	"context"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/net"
	"github.com/sudoraft/valtopo-agent/internal/paths"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// networkCollector collects traffic rates and error counts per interface.
type networkCollector struct {
	mu       sync.Mutex
	previous map[string]net.IOCountersStat
	at       time.Time
}

// newNetworkCollector creates the network collector, which keeps the previous counters to compute rates.
func newNetworkCollector() *networkCollector {
	return &networkCollector{previous: map[string]net.IOCountersStat{}}
}

func (*networkCollector) ID() string                     { return "network" }
func (*networkCollector) Kind() Kind                     { return KindMetric }
func (*networkCollector) DefaultEnabled() bool           { return true }
func (*networkCollector) DefaultInterval() time.Duration { return 60 * time.Second }
func (*networkCollector) Hint() string                   { return "" }

func (c *networkCollector) Collect(ctx context.Context, env *Env, out *Result) error {
	counters, err := net.IOCountersWithContext(ctx, true)
	if err != nil {
		return err
	}
	up := map[string]bool{}
	if list, err := net.InterfacesWithContext(ctx); err == nil {
		for _, iface := range list {
			up[iface.Name] = slices.Contains(iface.Flags, "up")
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	elapsed := now.Sub(c.at)
	current := map[string]net.IOCountersStat{}
	interfaces := []protocol.Network{}
	for _, counter := range counters {
		// Interfaces that are down or never carried a byte (unused ports, macOS service interfaces) are noise.
		if isUp, known := up[counter.Name]; (known && !isUp) || (counter.BytesRecv == 0 && counter.BytesSent == 0) {
			continue
		}
		if skipInterface(counter.Name) || enslaved(counter.Name) || matchAny(env.Filters.Interfaces, counter.Name) {
			continue
		}
		current[counter.Name] = counter
		item := protocol.Network{Iface: truncate(counter.Name, 128), ErrorsIn: counter.Errin, ErrorsOut: counter.Errout}
		if previous, ok := c.previous[counter.Name]; ok {
			item.RxBps = rate(previous.BytesRecv, counter.BytesRecv, elapsed)
			item.TxBps = rate(previous.BytesSent, counter.BytesSent, elapsed)
		}
		if len(interfaces) < 64 {
			interfaces = append(interfaces, item)
		}
	}
	c.previous, c.at = current, now
	out.Sample.Network = interfaces
	return nil
}

// virtualInterfaces are name prefixes of loopback and virtual interfaces. Container bridges and overlays (and the
// veth every container creates) carry traffic that the physical interface counts again. On macOS, awdl and llw
// (AirDrop) and the utun tunnels the system keeps open for iCloud are internals whose traffic also crosses en0.
var virtualInterfaces = []string{
	"lo", "Loopback", "veth", "docker", "br-", "virbr", "cni", "flannel", "cali", "cilium", "vxlan", "kube-",
	"lxcbr", "lxdbr", "podman", "vEthernet", "awdl", "llw", "utun",
}

// skipInterface skips loopback and virtual interfaces.
func skipInterface(name string) bool {
	for _, prefix := range virtualInterfaces {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// enslaved reports a Linux interface that belongs to a bond or bridge: its traffic is counted on the bond or
// bridge as well.
func enslaved(name string) bool {
	if runtime.GOOS != "linux" {
		return false
	}
	_, err := os.Lstat(paths.HostPath("/sys/class/net/" + name + "/master"))
	return err == nil
}
