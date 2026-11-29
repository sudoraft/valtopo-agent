package collector

import (
	"context"
	"testing"

	"github.com/shirou/gopsutil/v4/net"
)

// TestGroupSockets checks listeners, direction and grouping on fixed socket records.
func TestGroupSockets(t *testing.T) {
	stats := []net.ConnectionStat{
		{Type: 1, Status: "LISTEN", Laddr: net.Addr{IP: "0.0.0.0", Port: 443}, Pid: 10},
		{Type: 1, Status: "LISTEN", Laddr: net.Addr{IP: "::", Port: 443}, Pid: 10},
		{Type: 1, Status: "LISTEN", Laddr: net.Addr{IP: "127.0.0.1", Port: 5432}, Pid: 20},
		{Type: 2, Laddr: net.Addr{IP: "0.0.0.0", Port: 53}, Pid: 30},
		{Type: 1, Status: "ESTABLISHED", Laddr: net.Addr{IP: "10.0.0.5", Port: 443}, Raddr: net.Addr{IP: "203.0.113.7", Port: 51000}, Pid: 10},
		{Type: 1, Status: "ESTABLISHED", Laddr: net.Addr{IP: "10.0.0.5", Port: 443}, Raddr: net.Addr{IP: "203.0.113.7", Port: 51001}, Pid: 10},
		{Type: 1, Status: "ESTABLISHED", Laddr: net.Addr{IP: "10.0.0.5", Port: 40000}, Raddr: net.Addr{IP: "::ffff:10.0.0.9", Port: 5432}, Pid: 10},
		{Type: 1, Status: "TIME_WAIT", Laddr: net.Addr{IP: "10.0.0.5", Port: 40001}, Raddr: net.Addr{IP: "10.0.0.9", Port: 5432}, Pid: 0},
	}
	names := map[int32]string{10: "nginx", 20: "postgres", 30: "dnsmasq"}
	got := groupSockets(stats, func(pid int32) string { return names[pid] })
	if len(got.Listeners) != 4 {
		t.Fatalf("listeners: %+v", got.Listeners)
	}
	if got.Listeners[0].Port != 53 || got.Listeners[0].Proto != "udp" || got.Listeners[0].Scope != "all" {
		t.Fatalf("udp listener: %+v", got.Listeners[0])
	}
	if got.Listeners[3].Scope != "loopback" || got.Listeners[3].Process != "postgres" {
		t.Fatalf("loopback listener: %+v", got.Listeners[3])
	}
	if len(got.Peers) != 2 {
		t.Fatalf("peers: %+v", got.Peers)
	}
	in, out := got.Peers[0], got.Peers[1]
	if in.Direction != "in" || in.Count != 2 || in.LocalPort != 443 || in.Scope != "public" || in.RemotePort != 0 {
		t.Fatalf("inbound peer: %+v", in)
	}
	if out.Direction != "out" || out.RemoteIP != "10.0.0.9" || out.RemotePort != 5432 || out.Scope != "private" {
		t.Fatalf("outbound peer: %+v", out)
	}
}

// TestConnectionsOnThisMachine runs the real collector and logs what it found (never fails on permissions).
func TestConnectionsOnThisMachine(t *testing.T) {
	result := &Result{}
	if err := (&connectionsCollector{}).Collect(context.Background(), &Env{}, result); err != nil {
		t.Skipf("connections not readable here: %v", err)
	}
	t.Logf("listeners=%d peers=%d hidden=%d total=%d", len(result.Sockets.Listeners), len(result.Sockets.Peers), result.Sockets.Hidden, result.Sockets.Total)
	for _, item := range result.Sockets.Listeners[:min(5, len(result.Sockets.Listeners))] {
		t.Logf("listen %+v", item)
	}
	for _, item := range result.Sockets.Peers[:min(5, len(result.Sockets.Peers))] {
		t.Logf("peer %+v", item)
	}
}
