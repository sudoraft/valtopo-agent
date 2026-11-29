//go:build !windows

package collector

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

// fakeDocker serves a Docker Engine API on a Unix socket and points DOCKER_HOST at it. It records the paths asked
// for and counts the connections that are still open.
type fakeDocker struct {
	mu    sync.Mutex
	paths []string
	open  int
}

func newFakeDocker(t *testing.T, list string, stats func(http.ResponseWriter)) *fakeDocker {
	t.Helper()
	// A socket path is limited to about a hundred bytes; t.TempDir is too long on macOS.
	dir, err := os.MkdirTemp("", "vt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "d.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeDocker{}
	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fake.mu.Lock()
			fake.paths = append(fake.paths, r.URL.Path)
			fake.mu.Unlock()
			if strings.HasSuffix(r.URL.Path, "/containers/json") {
				w.Write([]byte(list))
				return
			}
			stats(w)
		}),
		ConnState: func(_ net.Conn, state http.ConnState) {
			fake.mu.Lock()
			defer fake.mu.Unlock()
			switch state {
			case http.StateNew:
				fake.open++
			case http.StateClosed, http.StateHijacked:
				fake.open--
			}
		},
	}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	t.Setenv("DOCKER_HOST", "unix://"+socket)
	return fake
}

// TestContainersHostileSocket feeds the collector a socket that answers with identifiers that are not container
// IDs, an oversized stats answer and nonsense counters. A socket can belong to an unprivileged user (rootless
// Podman, Docker Desktop), so none of it may crash the agent or be turned into a request.
func TestContainersHostileSocket(t *testing.T) {
	good := strings.Repeat("ab", 32)
	list := `[
		{"Id":"bad id\n","Names":["/control"],"State":"running"},
		{"Id":"../../version","Names":["/traversal"],"State":"running"},
		{"Id":"","Names":[],"State":"running","Ports":[{"PrivatePort":-1,"PublicPort":70000,"Type":"` + strings.Repeat("t", 5000) + `"}]},
		{"Id":"` + good + `","Names":["/` + strings.Repeat("n", 5000) + `"],"State":"running"}
	]`
	fake := newFakeDocker(t, list, func(w http.ResponseWriter) {
		w.Write([]byte(`{"memory_stats":{"usage":1,"stats":{"` + strings.Repeat("k", maxStatsBody) + `":1}}}`))
	})
	collector := newContainersCollector()
	for range 2 {
		containers, err := collector.list(context.Background())
		if err != nil || len(containers) != 4 {
			t.Fatalf("unexpected result: %d containers, %v", len(containers), err)
		}
		for _, item := range containers {
			if len(item.Name) > 256 || item.MemBytes != 0 || (len(item.Ports) > 0 && utf8.RuneCountInString(item.Ports[0]) > 100) {
				t.Fatalf("hostile answer was not bounded: %d bytes of name, mem=%d, ports=%d", len(item.Name), item.MemBytes, len(item.Ports))
			}
		}
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	for _, path := range fake.paths {
		if strings.HasSuffix(path, "/stats") && path != "/containers/"+good+"/stats" {
			t.Errorf("a made-up identifier reached the API: %q", path)
		}
	}
}

// TestContainersCloseConnections checks that a collection leaves no connection to the Docker socket behind: the
// daemon never closes idle connections itself, so they would pile up with every run.
func TestContainersCloseConnections(t *testing.T) {
	id := strings.Repeat("cd", 32)
	fake := newFakeDocker(t, `[{"Id":"`+id+`","Names":["/web"],"State":"running"}]`, func(w http.ResponseWriter) {
		w.Write([]byte(`{"cpu_stats":{"cpu_usage":{"total_usage":5},"system_cpu_usage":10,"online_cpus":2},"pids_stats":{"current":3}}`))
	})
	collector := newContainersCollector()
	for range 3 {
		containers, err := collector.list(context.Background())
		if err != nil || len(containers) != 1 || containers[0].Pids != 3 {
			t.Fatalf("unexpected result: %+v %v", containers, err)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		fake.mu.Lock()
		open := fake.open
		fake.mu.Unlock()
		if open == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d connections to the socket are still open after the collection", open)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
