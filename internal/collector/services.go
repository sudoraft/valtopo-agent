package collector

import (
	"context"
	"runtime"
	"time"
)

// servicesCollector collects service states: systemd on Linux, the Service Control Manager on Windows, launchd on
// macOS. Only running and failed services are sent, so hundreds of inactive units do not bloat the report.
type servicesCollector struct{}

func (servicesCollector) ID() string                     { return "services" }
func (servicesCollector) Kind() Kind                     { return KindMetric }
func (servicesCollector) DefaultEnabled() bool           { return true }
func (servicesCollector) DefaultInterval() time.Duration { return 5 * time.Minute }

func (servicesCollector) Hint() string {
	if runtime.GOOS == "darwin" {
		return "sudo launchctl print system  # system services are listed only for root"
	}
	return ""
}

func (servicesCollector) Collect(ctx context.Context, _ *Env, out *Result) error {
	services, err := listServices(ctx)
	if err != nil {
		return err
	}
	if len(services) > 1000 {
		services = services[:1000]
	}
	out.Sample.Services = services
	return nil
}
