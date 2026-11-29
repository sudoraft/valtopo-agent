package collector

import (
	"bufio"
	"context"
	"net"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/sudoraft/valtopo-agent/internal/paths"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// hostCollector collects the operating system, kernel, uptime, CPU model and IP addresses (inventory).
type hostCollector struct{}

func (hostCollector) ID() string                     { return "host" }
func (hostCollector) Kind() Kind                     { return KindInventory }
func (hostCollector) DefaultEnabled() bool           { return true }
func (hostCollector) DefaultInterval() time.Duration { return time.Hour }
func (hostCollector) Hint() string                   { return "" }

func (hostCollector) Collect(ctx context.Context, env *Env, out *Result) error {
	info, err := host.InfoWithContext(ctx)
	if err != nil {
		return err
	}
	result := &protocol.Host{
		Hostname: truncate(Hostname(), 200), OS: info.Platform, OSVersion: info.PlatformVersion,
		Kernel: truncate(info.KernelVersion, 200), Arch: Arch(), UptimeSec: info.Uptime, IPs: addresses(env),
	}
	switch runtime.GOOS {
	case "linux":
		if name, version := osRelease(); name != "" {
			result.OS, result.OSVersion = name, version
		}
	case "darwin":
		result.OS = "macOS"
	}
	result.OS, result.OSVersion = truncate(result.OS, 100), truncate(result.OSVersion, 100)
	if cpus, err := cpu.InfoWithContext(ctx); err == nil && len(cpus) > 0 {
		result.CPUModel = truncate(strings.TrimSpace(cpus[0].ModelName), 200)
	}
	out.Host = result
	return nil
}

// Hostname is the machine name. Inside Docker the host's name (/host/etc/hostname) is used, not the container's.
func Hostname() string {
	if os.Getenv("HOST_ROOT") != "" {
		if data, err := os.ReadFile(paths.HostPath("/etc/hostname")); err == nil {
			if name := strings.TrimSpace(string(data)); name != "" {
				return name
			}
		}
	}
	name, _ := os.Hostname()
	return name
}

// Arch is the architecture name the server expects (amd64, arm64, arm, 386).
func Arch() string { return runtime.GOARCH }

// osRelease reads the distribution name and version from /etc/os-release (e.g. "Ubuntu", "24.04.1 LTS (Noble Numbat)").
func osRelease() (string, string) {
	file, err := os.Open(paths.HostPath("/etc/os-release"))
	if err != nil {
		return "", ""
	}
	defer file.Close()
	values := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		key, value, ok := strings.Cut(scanner.Text(), "=")
		if ok {
			values[key] = strings.Trim(value, `"'`)
		}
	}
	return values["NAME"], values["VERSION"]
}

// addresses returns the machine's IP addresses, skipping loopback, link-local (fe80::, 169.254.) and interfaces
// excluded in the privacy settings. The first address is shown as the agent's IP in the panel, so IPv4 comes first.
func addresses(env *Env) []string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return []string{}
	}
	ips := []string{}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || skipInterface(iface.Name) || matchAny(env.Filters.Interfaces, iface.Name) {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP.IsLoopback() || ipNet.IP.IsLinkLocalUnicast() {
				continue
			}
			ips = append(ips, ipNet.IP.String())
		}
	}
	sort.SliceStable(ips, func(i, j int) bool {
		return net.ParseIP(ips[i]).To4() != nil && net.ParseIP(ips[j]).To4() == nil
	})
	if len(ips) > 64 {
		ips = ips[:64]
	}
	return ips
}
