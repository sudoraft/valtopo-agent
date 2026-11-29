package collector

import (
	"context"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// cpuCollector collects CPU usage, core count and the one-minute load average.
type cpuCollector struct{}

func (cpuCollector) ID() string                     { return "cpu" }
func (cpuCollector) Kind() Kind                     { return KindMetric }
func (cpuCollector) DefaultEnabled() bool           { return true }
func (cpuCollector) DefaultInterval() time.Duration { return 30 * time.Second }
func (cpuCollector) Hint() string                   { return "" }

// Collect uses Percent(0), which averages since the previous call (or since start-up on the first call), so the
// collector does not have to block for a whole sampling interval.
func (cpuCollector) Collect(ctx context.Context, _ *Env, out *Result) error {
	percents, err := cpu.PercentWithContext(ctx, 0, false)
	if err != nil || len(percents) == 0 {
		return err
	}
	cores, _ := cpu.CountsWithContext(ctx, true)
	sample := &protocol.CPU{Usage: clampPct(percents[0]), Cores: cores}
	// Windows has no load average; the field stays 0.
	if average, err := load.AvgWithContext(ctx); err == nil {
		sample.Load1 = round(average.Load1)
	}
	out.Sample.CPU = sample
	return nil
}
