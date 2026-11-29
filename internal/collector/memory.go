package collector

import (
	"context"
	"time"

	"github.com/shirou/gopsutil/v4/mem"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// memoryCollector collects memory and swap usage.
type memoryCollector struct{}

func (memoryCollector) ID() string                     { return "memory" }
func (memoryCollector) Kind() Kind                     { return KindMetric }
func (memoryCollector) DefaultEnabled() bool           { return true }
func (memoryCollector) DefaultInterval() time.Duration { return 30 * time.Second }
func (memoryCollector) Hint() string                   { return "" }

func (memoryCollector) Collect(ctx context.Context, _ *Env, out *Result) error {
	virtual, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil {
		return err
	}
	sample := &protocol.Memory{UsedPct: clampPct(virtual.UsedPercent), TotalBytes: virtual.Total}
	if swap, err := mem.SwapMemoryWithContext(ctx); err == nil && swap.Total > 0 {
		sample.SwapUsedPct = clampPct(swap.UsedPercent)
	}
	out.Sample.Memory = sample
	return nil
}
