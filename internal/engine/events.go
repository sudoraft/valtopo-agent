package engine

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/collector"
	"github.com/sudoraft/valtopo-agent/internal/i18n"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
	"github.com/sudoraft/valtopo-agent/internal/store"
)

// Event severities.
const (
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

// Thresholds decide when usage becomes an event (config.yaml, monitoring section).
type Thresholds struct {
	CPU    float64
	Memory float64
	Disk   float64
}

// sustained is how many samples in a row CPU or memory must stay above (or back below) the threshold: three
// samples are 90 seconds, so a short spike does not make an event.
const sustained = 3

// Emit writes an event to the local event log and to the agent log.
func (e *Engine) Emit(ctx context.Context, severity, kind, subject string, message *i18n.Message) {
	if err := e.Store.AddEvent(ctx, store.Event{Severity: severity, Kind: kind, Subject: subject, Message: message}); err != nil {
		e.Log.Error("could not write an event", "error", err)
		return
	}
	e.Log.Info("event", "severity", severity, "kind", kind, "subject", subject, "message", message.Error())
}

// watcher remembers the previous state of the machine and turns changes into events. The first observation of
// every section is a baseline: a restart does not report every running container as started.
type watcher struct {
	cpuHigh, memoryHigh   bool
	cpuCount, memoryCount int
	// cpuAt and memoryAt are the readings already counted: with a long interval the same reading is seen by
	// several watch passes and must count once.
	cpuAt, memoryAt time.Time
	disks           map[string]bool
	containers      map[string]containerState
	services        map[string]string
	listeners       map[string]collector.Listener
	smart           map[string]bool
	seen            map[string]bool
}

// containerState is what the watcher compares between two container readings.
type containerState struct {
	state, health, image string
}

// watch compares the latest view with the previous one and emits events. It runs after every sample.
func (e *Engine) watch(ctx context.Context) {
	e.mu.Lock()
	latest := e.latest
	sockets := e.latest.Sockets
	collectedAt := map[string]time.Time{}
	collected := map[string]bool{}
	for id, at := range e.latest.CollectedAt {
		collectedAt[id], collected[id] = at, !at.IsZero()
	}
	e.mu.Unlock()
	w := &e.watcher
	if w.seen == nil {
		w.seen = map[string]bool{}
	}
	limits := e.Thresholds
	sample := latest.Sample

	if at := collectedAt["cpu"]; sample.CPU != nil && limits.CPU > 0 && at.After(w.cpuAt) {
		w.cpuAt = at
		e.sustain(ctx, &w.cpuHigh, &w.cpuCount, sample.CPU.Usage, limits.CPU, "cpu")
	}
	if at := collectedAt["memory"]; sample.Memory != nil && limits.Memory > 0 && at.After(w.memoryAt) {
		w.memoryAt = at
		e.sustain(ctx, &w.memoryHigh, &w.memoryCount, sample.Memory.UsedPct, limits.Memory, "memory")
	}
	if collected["disk"] && limits.Disk > 0 {
		e.watchDisks(ctx, sample.Disks, limits.Disk)
	}
	if collected["containers"] {
		e.watchContainers(ctx, sample.Containers)
	}
	if collected["services"] {
		e.watchServices(ctx, sample.Services)
	}
	if collected["diskHealth"] {
		e.watchSmart(ctx, sample.DiskHealth)
	}
	if collected["connections"] && sockets != nil {
		e.watchListeners(ctx, sockets.Listeners)
	}
}

// sustain tracks a usage figure that must stay above (or below) its threshold for several samples.
func (e *Engine) sustain(ctx context.Context, high *bool, count *int, value, limit float64, kind string) {
	crossing := (!*high && value >= limit) || (*high && value < limit-10)
	if !crossing {
		*count = 0
		return
	}
	*count++
	if *count < sustained {
		return
	}
	*count = 0
	*high = !*high
	figure := strconv.FormatFloat(value, 'f', 0, 64)
	if *high {
		e.Emit(ctx, SeverityWarning, kind+".high", kind, i18n.New("event."+kind+"High", "value", figure, "limit", strconv.FormatFloat(limit, 'f', 0, 64)))
	} else {
		e.Emit(ctx, SeverityInfo, kind+".normal", kind, i18n.New("event."+kind+"Normal", "value", figure))
	}
}

// watchDisks reports mount points crossing the disk threshold (and recovering 5 points below it).
func (e *Engine) watchDisks(ctx context.Context, disks []protocol.Disk, limit float64) {
	w := &e.watcher
	baseline := !w.seen["disk"]
	w.seen["disk"] = true
	if w.disks == nil {
		w.disks = map[string]bool{}
	}
	for _, disk := range disks {
		full, known := w.disks[disk.Mount]
		value := strconv.FormatFloat(disk.UsedPct, 'f', 0, 64)
		switch {
		case !full && disk.UsedPct >= limit:
			w.disks[disk.Mount] = true
			severity := SeverityWarning
			if disk.UsedPct >= 95 {
				severity = SeverityCritical
			}
			e.Emit(ctx, severity, "disk.full", disk.Mount, i18n.New("event.diskFull", "mount", disk.Mount, "value", value))
		case full && disk.UsedPct < limit-5:
			w.disks[disk.Mount] = false
			if known && !baseline {
				e.Emit(ctx, SeverityInfo, "disk.normal", disk.Mount, i18n.New("event.diskNormal", "mount", disk.Mount, "value", value))
			}
		case !known:
			w.disks[disk.Mount] = false
		}
	}
}

// watchContainers reports containers that appear, disappear, start, stop or change health.
func (e *Engine) watchContainers(ctx context.Context, containers []protocol.Container) {
	w := &e.watcher
	current := map[string]containerState{}
	for _, item := range containers {
		current[item.Name] = containerState{state: item.State, health: item.Health, image: item.Image}
	}
	if !w.seen["containers"] {
		w.seen["containers"], w.containers = true, current
		return
	}
	for name, now := range current {
		before, existed := w.containers[name]
		switch {
		case !existed:
			e.Emit(ctx, SeverityInfo, "container.created", name, i18n.New("event.containerCreated", "name", name, "image", now.image))
		case before.state != now.state && now.state == "running":
			e.Emit(ctx, SeverityInfo, "container.started", name, i18n.New("event.containerStarted", "name", name))
		case before.state == "running" && now.state != "running":
			severity := SeverityWarning
			if now.state == "dead" {
				severity = SeverityCritical
			}
			e.Emit(ctx, severity, "container.stopped", name, i18n.New("event.containerStopped", "name", name, "state", now.state))
		}
		if existed && before.health != now.health && now.state == "running" {
			switch now.health {
			case "unhealthy":
				e.Emit(ctx, SeverityCritical, "container.unhealthy", name, i18n.New("event.containerUnhealthy", "name", name))
			case "healthy":
				if before.health == "unhealthy" {
					e.Emit(ctx, SeverityInfo, "container.healthy", name, i18n.New("event.containerHealthy", "name", name))
				}
			}
		}
	}
	for name := range w.containers {
		if _, ok := current[name]; !ok {
			e.Emit(ctx, SeverityInfo, "container.removed", name, i18n.New("event.containerRemoved", "name", name))
		}
	}
	w.containers = current
}

// watchServices reports services that fail or recover.
func (e *Engine) watchServices(ctx context.Context, services []protocol.Service) {
	w := &e.watcher
	current := map[string]string{}
	for _, item := range services {
		current[item.Name] = item.State
	}
	if !w.seen["services"] {
		w.seen["services"], w.services = true, current
		return
	}
	for name, state := range current {
		before, existed := w.services[name]
		if !existed || before == state {
			continue
		}
		if state == "failed" {
			e.Emit(ctx, SeverityCritical, "service.failed", name, i18n.New("event.serviceFailed", "name", name))
		} else if before == "failed" {
			e.Emit(ctx, SeverityInfo, "service.recovered", name, i18n.New("event.serviceRecovered", "name", name, "state", state))
		}
	}
	w.services = current
}

// watchSmart reports disks whose SMART health turns bad.
func (e *Engine) watchSmart(ctx context.Context, devices []protocol.DiskHealth) {
	w := &e.watcher
	current := map[string]bool{}
	for _, item := range devices {
		current[item.Device] = item.Healthy
	}
	baseline := !w.seen["smart"]
	w.seen["smart"] = true
	for device, healthy := range current {
		before, existed := w.smart[device]
		if !healthy && (baseline || !existed || before) {
			e.Emit(ctx, SeverityCritical, "smart.failing", device, i18n.New("event.smartFailing", "device", device))
		}
	}
	w.smart = current
}

// watchListeners reports ports that start or stop accepting connections. A new port reachable from other machines
// is a warning: it is how an unexpected service, or an intruder's backdoor, shows up first.
func (e *Engine) watchListeners(ctx context.Context, listeners []collector.Listener) {
	w := &e.watcher
	current := map[string]collector.Listener{}
	for _, item := range listeners {
		// UDP client sockets (DNS lookups, QUIC) come and go every minute; only TCP listeners are tracked.
		if item.Proto == "tcp" {
			current[listenerKey(item)] = item
		}
	}
	if !w.seen["listeners"] {
		w.seen["listeners"], w.listeners = true, current
		return
	}
	for key, item := range current {
		if _, existed := w.listeners[key]; existed {
			continue
		}
		severity := SeverityInfo
		if item.Scope != "loopback" {
			severity = SeverityWarning
		}
		e.Emit(ctx, severity, "port.opened", key, i18n.New("event.portOpened", "port", portLabel(item), "process", processLabel(item.Process)))
	}
	for key, item := range w.listeners {
		if _, ok := current[key]; !ok {
			e.Emit(ctx, SeverityInfo, "port.closed", key, i18n.New("event.portClosed", "port", portLabel(item), "process", processLabel(item.Process)))
		}
	}
	w.listeners = current
}

// listenerKey identifies a listener across samples.
func listenerKey(item collector.Listener) string {
	return item.Proto + " " + portLabel(item)
}

// portLabel is "0.0.0.0:443/tcp" style text.
func portLabel(item collector.Listener) string {
	address := item.Address
	if strings.Contains(address, ":") {
		address = "[" + address + "]"
	}
	return address + ":" + strconv.FormatUint(uint64(item.Port), 10) + "/" + item.Proto
}

// processLabel names an unknown owner.
func processLabel(name string) string {
	if name == "" {
		return "?"
	}
	return name
}
