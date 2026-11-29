package collector

import (
	"context"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

// Limits of the connections collector's output (the UI draws every item on the map).
const (
	maxListeners = 300
	maxPeers     = 400
)

// Sockets is what the connections collector found: the ports this machine listens on and the machines it talks to,
// grouped per process. It feeds the local UI's connection map only and is never sent to the server: remote
// addresses say a lot about a network, and the server contract has no place for them.
type Sockets struct {
	Listeners []Listener `json:"listeners"`
	Peers     []Peer     `json:"peers"`
	// Hidden counts sockets whose owning process could not be read (processes of other users without privileges).
	Hidden int `json:"hidden"`
	// Total is the number of sockets seen before grouping.
	Total int `json:"total"`
}

// Listener is a port this machine accepts connections (TCP) or datagrams (UDP) on.
type Listener struct {
	Proto   string `json:"proto"`
	Address string `json:"address"`
	Port    uint32 `json:"port"`
	Process string `json:"process,omitempty"`
	PID     int32  `json:"pid,omitempty"`
	// Scope is loopback (this machine only), all (every interface) or address (one interface).
	Scope string `json:"scope"`
}

// Peer is a group of established TCP connections between one local process and one remote address.
type Peer struct {
	// Direction is in (the remote side connected to one of our listeners) or out (we connected to it).
	Direction string `json:"direction"`
	Process   string `json:"process,omitempty"`
	PID       int32  `json:"pid,omitempty"`
	// LocalPort is the listener the remote side connected to (in only).
	LocalPort uint32 `json:"localPort,omitempty"`
	RemoteIP  string `json:"remoteIp"`
	// RemotePort is the port we connected to (out only; the remote port of inbound connections is random).
	RemotePort uint32 `json:"remotePort,omitempty"`
	// Scope is loopback, private (RFC 1918, link-local, ULA) or public.
	Scope string `json:"scope"`
	Count int    `json:"count"`
}

// connectionsCollector lists listening sockets and established connections. Only addresses, ports and the process
// name are read; command lines and payloads never are.
type connectionsCollector struct{}

func (*connectionsCollector) ID() string                     { return "connections" }
func (*connectionsCollector) Kind() Kind                     { return KindLocal }
func (*connectionsCollector) DefaultEnabled() bool           { return true }
func (*connectionsCollector) DefaultInterval() time.Duration { return 60 * time.Second }

func (*connectionsCollector) Hint() string { return (&processesCollector{}).Hint() }

func (*connectionsCollector) Collect(ctx context.Context, _ *Env, out *Result) error {
	stats, err := net.ConnectionsWithContext(ctx, "inet")
	if err != nil {
		return permissionAware(err)
	}
	out.Sockets = groupSockets(stats, processNames(ctx))
	return nil
}

// processNames returns a cached pid → name lookup for one collection.
func processNames(ctx context.Context) func(int32) string {
	names := map[int32]string{}
	return func(pid int32) string {
		if pid <= 0 {
			return ""
		}
		if name, ok := names[pid]; ok {
			return name
		}
		name := ""
		if proc, err := process.NewProcessWithContext(ctx, pid); err == nil {
			name, _ = proc.NameWithContext(ctx)
		}
		names[pid] = truncate(name, 128)
		return names[pid]
	}
}

// groupSockets turns raw socket records into listeners and grouped peers.
func groupSockets(stats []net.ConnectionStat, nameOf func(int32) string) *Sockets {
	result := &Sockets{Listeners: []Listener{}, Peers: []Peer{}, Total: len(stats)}
	listening := map[string]bool{}
	seenListener := map[string]bool{}
	for _, stat := range stats {
		proto := protoOf(stat)
		if !isListener(stat, proto) {
			continue
		}
		key := proto + "|" + stat.Laddr.IP + "|" + itoa(stat.Laddr.Port)
		listening[proto+"|"+itoa(stat.Laddr.Port)] = true
		if seenListener[key] {
			continue
		}
		seenListener[key] = true
		if stat.Pid <= 0 {
			result.Hidden++
		}
		result.Listeners = append(result.Listeners, Listener{
			Proto: proto, Address: normalizeIP(stat.Laddr.IP), Port: stat.Laddr.Port, Process: nameOf(stat.Pid), PID: max(stat.Pid, 0),
			Scope: listenerScope(stat.Laddr.IP),
		})
	}

	peers := map[string]*Peer{}
	for _, stat := range stats {
		proto := protoOf(stat)
		if proto != "tcp" || stat.Status != "ESTABLISHED" || stat.Raddr.IP == "" || stat.Raddr.Port == 0 {
			continue
		}
		if stat.Pid <= 0 {
			result.Hidden++
		}
		peer := Peer{Process: nameOf(stat.Pid), PID: max(stat.Pid, 0), RemoteIP: normalizeIP(stat.Raddr.IP), Scope: addressScope(stat.Raddr.IP)}
		if listening["tcp|"+itoa(stat.Laddr.Port)] {
			peer.Direction, peer.LocalPort = "in", stat.Laddr.Port
		} else {
			peer.Direction, peer.RemotePort = "out", stat.Raddr.Port
		}
		key := strings.Join([]string{peer.Direction, peer.Process, itoa(peer.PID), peer.RemoteIP, itoa(peer.LocalPort), itoa(peer.RemotePort)}, "|")
		if existing, ok := peers[key]; ok {
			existing.Count++
			continue
		}
		peer.Count = 1
		peers[key] = &peer
	}
	for _, peer := range peers {
		result.Peers = append(result.Peers, *peer)
	}

	sort.Slice(result.Listeners, func(i, j int) bool {
		a, b := result.Listeners[i], result.Listeners[j]
		if a.Port != b.Port {
			return a.Port < b.Port
		}
		if a.Proto != b.Proto {
			return a.Proto < b.Proto
		}
		return a.Address < b.Address
	})
	sort.Slice(result.Peers, func(i, j int) bool {
		a, b := result.Peers[i], result.Peers[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.RemoteIP+itoa(a.RemotePort) < b.RemoteIP+itoa(b.RemotePort)
	})
	if len(result.Listeners) > maxListeners {
		result.Listeners = result.Listeners[:maxListeners]
	}
	if len(result.Peers) > maxPeers {
		result.Peers = result.Peers[:maxPeers]
	}
	return result
}

// protoOf returns tcp or udp (gopsutil reports the socket type: 1 stream, 2 datagram).
func protoOf(stat net.ConnectionStat) string {
	if stat.Type == 2 {
		return "udp"
	}
	return "tcp"
}

// isListener reports whether the socket accepts connections: a listening TCP socket, or a UDP socket without a
// remote address.
func isListener(stat net.ConnectionStat, proto string) bool {
	if stat.Laddr.Port == 0 {
		return false
	}
	if proto == "tcp" {
		return stat.Status == "LISTEN"
	}
	return stat.Raddr.IP == "" || stat.Raddr.IP == "*" || stat.Raddr.Port == 0
}

// normalizeIP strips zones and IPv4 mapping, so the same machine always has the same label.
func normalizeIP(value string) string {
	if value == "" || value == "*" {
		return "*"
	}
	addr, err := netip.ParseAddr(value)
	if err != nil {
		return value
	}
	return addr.Unmap().WithZone("").String()
}

// listenerScope classifies a listening address.
func listenerScope(value string) string {
	if value == "" || value == "*" {
		return "all"
	}
	addr, err := netip.ParseAddr(value)
	switch {
	case err != nil:
		return "address"
	case addr.IsUnspecified():
		return "all"
	case addr.Unmap().IsLoopback():
		return "loopback"
	default:
		return "address"
	}
}

// addressScope classifies a remote address.
func addressScope(value string) string {
	addr, err := netip.ParseAddr(value)
	if err != nil {
		return "public"
	}
	addr = addr.Unmap()
	switch {
	case addr.IsLoopback():
		return "loopback"
	case addr.IsPrivate(), addr.IsLinkLocalUnicast(), addr.IsUnspecified():
		return "private"
	default:
		return "public"
	}
}

// itoa formats a port or a pid.
func itoa[T ~int32 | ~uint32](value T) string {
	return strconv.FormatInt(int64(value), 10)
}
