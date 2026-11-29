// Package collector contains the agent's data collectors. Each collector lives in its own file and implements the
// same interface; platform-specific parts are in *_linux.go, *_windows.go and *_darwin.go files.
//
// Collectors never crash on missing permissions: when the operating system refuses access they return Denied, and
// when the platform has no equivalent they return Unsupported. The agent reports that state to the server and shows
// the local administrator how to fix it.
package collector

import (
	"context"
	"errors"
	"math"
	"path"
	"strings"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/i18n"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
)

// Collector states (same values as the server contract).
const (
	StateOK          = "ok"
	StateDenied      = "denied"
	StateDisabled    = "disabled"
	StateUnsupported = "unsupported"
)

// Kind is the kind of data a collector produces.
type Kind int

const (
	// KindMetric collectors write into the report sample.
	KindMetric Kind = iota
	// KindInventory collectors write into the inventory (host information, packages).
	KindInventory
	// KindLocal collectors feed the local UI only; their output and state are never sent to the server.
	KindLocal
)

// Filters are the privacy settings: matching mount points, network interfaces and packages are never sent (globs).
type Filters struct {
	Mounts     []string
	Interfaces []string
	Packages   []string
}

// Env is passed to a collector on every run.
type Env struct {
	Filters Filters
}

// PackageList is the list of installed packages (name → version).
type PackageList struct {
	Manager string            `json:"manager"`
	Items   map[string]string `json:"items"`
}

// Result is where collectors write their output.
type Result struct {
	Sample   *protocol.Sample
	Host     *protocol.Host
	Packages *PackageList
	Sockets  *Sockets
}

// Collector is the interface every collector implements.
type Collector interface {
	ID() string
	Kind() Kind
	DefaultEnabled() bool
	DefaultInterval() time.Duration
	// Hint is a command the administrator can run on this platform when access is denied (empty if none).
	Hint() string
	Collect(ctx context.Context, env *Env, out *Result) error
}

// StatusError reports a "permission denied" or "not supported" state with a localizable reason.
type StatusError struct {
	State  string
	Reason *i18n.Message
}

// Error returns the state and the English reason.
func (e *StatusError) Error() string { return e.State + ": " + e.Reason.Error() }

// Denied reports that the operating system refused access.
func Denied(key string, pairs ...string) error {
	return &StatusError{State: StateDenied, Reason: i18n.New(key, pairs...)}
}

// Unsupported reports that the collector has no equivalent on this platform.
func Unsupported(key string, pairs ...string) error {
	return &StatusError{State: StateUnsupported, Reason: i18n.New(key, pairs...)}
}

// StateOf turns a Collect error into the state reported to the server and a localizable reason (nil when ok).
// Unexpected errors are reported as "denied": the server contract has no separate error state, and the
// administrator reads the cause from the reason.
func StateOf(err error) (string, *i18n.Message) {
	if err == nil {
		return StateOK, nil
	}
	var status *StatusError
	if errors.As(err, &status) {
		return status.State, status.Reason
	}
	key := "reason.error"
	if IsPermissionError(err) {
		key = "reason.permission"
	}
	return StateDenied, i18n.New(key, "detail", truncate(err.Error(), 250))
}

// All returns every collector in a fixed order.
func All() []Collector {
	return []Collector{
		&cpuCollector{}, &memoryCollector{}, newDiskCollector(), newNetworkCollector(),
		&hostCollector{}, &packagesCollector{}, &servicesCollector{}, newContainersCollector(),
		newProcessesCollector(), &diskHealthCollector{}, &connectionsCollector{},
	}
}

// IsPermissionError reports whether err is an access denial.
func IsPermissionError(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "permission denied") || strings.Contains(text, "access is denied") || strings.Contains(text, "operation not permitted")
}

// permissionAware turns an access denial into Denied and returns other errors unchanged.
func permissionAware(err error) error {
	if IsPermissionError(err) {
		return Denied("reason.permission", "detail", truncate(err.Error(), 250))
	}
	return err
}

// matchAny reports whether name matches one of the glob patterns.
func matchAny(patterns []string, name string) bool {
	for _, pattern := range patterns {
		if pattern == "" {
			continue
		}
		if ok, _ := path.Match(pattern, name); ok || pattern == name {
			return true
		}
	}
	return false
}

// round rounds to two decimals to keep the payload small.
func round(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	return math.Round(value*100) / 100
}

// clampPct limits a percentage to 0–100; the server rejects values outside that range.
func clampPct(value float64) float64 {
	return math.Max(0, math.Min(100, round(value)))
}

// truncate cuts text at a character limit without splitting multi-byte characters.
func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	count := 0
	for index := range value {
		if count == limit {
			return value[:index]
		}
		count++
	}
	return value
}

// rate is the per-second rate between two counter readings; 0 if the counter was reset.
func rate(previous, current uint64, elapsed time.Duration) float64 {
	if elapsed <= 0 || current < previous {
		return 0
	}
	return round(float64(current-previous) / elapsed.Seconds())
}
