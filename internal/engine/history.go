package engine

import "time"

// The local UI draws small charts from a short in-memory history: two hours of machine metrics (one point per
// 30-second sample) and one hour per container. It is not persisted and never sent; a restart starts it over.
const (
	hostHistoryPoints      = 240
	containerHistoryPoints = 60
)

// HostPoint is one point of the machine's history.
type HostPoint struct {
	At      time.Time `json:"at"`
	CPU     float64   `json:"cpu"`
	Memory  float64   `json:"memory"`
	Disk    float64   `json:"disk"`
	RxBps   float64   `json:"rxBps"`
	TxBps   float64   `json:"txBps"`
	Running int       `json:"running"`
}

// ContainerPoint is one point of a container's history.
type ContainerPoint struct {
	At       time.Time `json:"at"`
	CPU      float64   `json:"cpu"`
	MemBytes uint64    `json:"memBytes"`
	RxBps    float64   `json:"rxBps"`
	TxBps    float64   `json:"txBps"`
}

// History is the chart data returned to the local UI.
type History struct {
	Host       []HostPoint                 `json:"host"`
	Containers map[string][]ContainerPoint `json:"containers"`
}

// history is the engine's ring of recent points.
type history struct {
	host       []HostPoint
	containers map[string][]ContainerPoint
	lastSeen   time.Time
}

// recordHistory appends the latest view to the history. Containers get a point only when the container collector
// produced new data, and containers that disappeared are dropped.
func (e *Engine) recordHistory() {
	e.mu.Lock()
	defer e.mu.Unlock()
	sample := e.latest.Sample
	if sample.CPU == nil && sample.Memory == nil {
		return
	}
	point := HostPoint{At: time.Now().UTC().Truncate(time.Second)}
	if sample.CPU != nil {
		point.CPU = sample.CPU.Usage
	}
	if sample.Memory != nil {
		point.Memory = sample.Memory.UsedPct
	}
	for _, disk := range sample.Disks {
		point.Disk = max(point.Disk, disk.UsedPct)
	}
	for _, network := range sample.Network {
		point.RxBps += network.RxBps
		point.TxBps += network.TxBps
	}
	for _, container := range sample.Containers {
		if container.State == "running" {
			point.Running++
		}
	}
	e.history.host = appendCapped(e.history.host, point, hostHistoryPoints)

	collected := e.latest.CollectedAt["containers"]
	if collected.IsZero() || !collected.After(e.history.lastSeen) {
		return
	}
	e.history.lastSeen = collected
	if e.history.containers == nil {
		e.history.containers = map[string][]ContainerPoint{}
	}
	present := map[string]bool{}
	for _, container := range sample.Containers {
		if container.State != "running" {
			continue
		}
		present[container.Name] = true
		e.history.containers[container.Name] = appendCapped(e.history.containers[container.Name], ContainerPoint{
			At: collected, CPU: container.CPUPct, MemBytes: container.MemBytes, RxBps: container.NetRxBps, TxBps: container.NetTxBps,
		}, containerHistoryPoints)
	}
	for name := range e.history.containers {
		if !present[name] {
			delete(e.history.containers, name)
		}
	}
}

// History returns a copy of the history.
func (e *Engine) History() History {
	e.mu.Lock()
	defer e.mu.Unlock()
	copy := History{Host: append([]HostPoint(nil), e.history.host...), Containers: map[string][]ContainerPoint{}}
	for name, points := range e.history.containers {
		copy.Containers[name] = append([]ContainerPoint(nil), points...)
	}
	if copy.Host == nil {
		copy.Host = []HostPoint{}
	}
	return copy
}

// appendCapped appends and keeps only the newest limit items.
func appendCapped[T any](list []T, item T, limit int) []T {
	list = append(list, item)
	if len(list) > limit {
		list = append(list[:0:0], list[len(list)-limit:]...)
	}
	return list
}
