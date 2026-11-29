package collector

import (
	"context"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/process"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// processesCollector collects the 10 processes using the most CPU (memory breaks ties). Disabled by default.
// Only the process name is sent; command-line arguments and environment variables (which may hold passwords or
// tokens) are never read.
type processesCollector struct {
	mu       sync.Mutex
	previous map[int32]processTimes
}

// processTimes is a process's total CPU time at the previous reading (used to compute a percentage).
type processTimes struct {
	total float64
	at    time.Time
}

// newProcessesCollector creates the process collector, which keeps the previous CPU times.
func newProcessesCollector() *processesCollector {
	return &processesCollector{previous: map[int32]processTimes{}}
}

func (*processesCollector) ID() string                     { return "processes" }
func (*processesCollector) Kind() Kind                     { return KindMetric }
func (*processesCollector) DefaultEnabled() bool           { return false }
func (*processesCollector) DefaultInterval() time.Duration { return 60 * time.Second }

func (*processesCollector) Hint() string {
	switch runtime.GOOS {
	case "linux":
		return "sudo systemctl edit valtopo-agent  # [Service] AmbientCapabilities=CAP_SYS_PTRACE CAP_DAC_READ_SEARCH"
	case "windows":
		return `sc.exe config ValtopoAgent obj= LocalSystem  # seeing all processes requires administrator rights`
	default:
		return ""
	}
}

func (c *processesCollector) Collect(ctx context.Context, _ *Env, out *Result) error {
	processes, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return permissionAware(err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	current := make(map[int32]processTimes, len(processes))
	list := make([]protocol.Process, 0, len(processes))
	readable := 0
	for _, proc := range processes {
		times, err := proc.TimesWithContext(ctx)
		if err != nil {
			continue
		}
		total := times.User + times.System
		// On macOS a process the agent may not inspect reads as 0 CPU time without an error.
		if total == 0 && runtime.GOOS == "darwin" {
			continue
		}
		readable++
		current[proc.Pid] = processTimes{total: total, at: now}
		name, _ := proc.NameWithContext(ctx)
		if name == "" {
			continue
		}
		cpuPct := 0.0
		if previous, ok := c.previous[proc.Pid]; ok && now.After(previous.at) && total >= previous.total {
			cpuPct = (total - previous.total) / now.Sub(previous.at).Seconds() * 100
		}
		memPct, _ := proc.MemoryPercentWithContext(ctx)
		list = append(list, protocol.Process{Name: truncate(name, 256), CPUPct: round(cpuPct), MemPct: clampPct(float64(memPct))})
	}
	c.previous = current
	if readable == 0 {
		return Denied("reason.processesUnreadable")
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].CPUPct != list[j].CPUPct {
			return list[i].CPUPct > list[j].CPUPct
		}
		return list[i].MemPct > list[j].MemPct
	})
	if len(list) > 10 {
		list = list[:10]
	}
	out.Sample.Processes = list
	return nil
}
