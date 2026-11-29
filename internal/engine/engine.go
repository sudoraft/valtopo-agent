// Package engine is the agent's main loop: it runs collectors on their intervals, queues samples and delivers the
// queue to the server.
//
// Delivery rule: the server rejects a second request from the same agent within 30 seconds. There is therefore a
// single delivery loop, and every request goes out at least 30 seconds after the previous response arrived.
// Samples pile up in the queue meanwhile and are sent in batches; inventory and reports share the same loop.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/collector"
	"github.com/sudoraft/valtopo-agent/internal/i18n"
	"github.com/sudoraft/valtopo-agent/internal/protocol"
	"github.com/sudoraft/valtopo-agent/internal/store"
	"github.com/sudoraft/valtopo-agent/internal/transport"
)

const (
	sampleInterval    = 30 * time.Second
	inventoryInterval = time.Minute
	collectTimeout    = 25 * time.Second
	// The outbox keeps at most 50 MB or 7 days of samples; beyond that the oldest samples are dropped. The inventory
	// is not queued: only its latest state is kept.
	outboxMaxAge   = 7 * 24 * time.Hour
	outboxMaxBytes = 50 << 20
	maxBackoff     = 5 * time.Minute
	authRetryDelay = 5 * time.Minute
	outboxKind     = "sample"
)

// Engine is the agent's main loop.
type Engine struct {
	Store      *store.Store
	Server     string
	Collectors []collector.Collector
	Log        *slog.Logger
	// Thresholds decide when CPU, memory and disk usage become events.
	Thresholds Thresholds

	mu      sync.Mutex
	lastRun map[string]time.Time
	latest  Latest
	history history
	// sending is held while a request is in flight, so a disconnect never races the delivery loop.
	sending  sync.Mutex
	lastSend lastSend
	// inventoryFailed (guarded by sending) lets a report go first after a failed inventory, so an inventory the
	// server keeps refusing cannot hold the samples back.
	inventoryFailed bool
	// sampling serializes samples: the loop and a sample requested by the local UI never run the watcher together.
	sampling sync.Mutex
	watcher  watcher
	// inventory serializes inventory runs. filterMu guards filterGen, which SetFilters bumps on every change of the
	// privacy patterns, so a run that collected with the old patterns can tell and drop its package list.
	inventory sync.Mutex
	filterMu  sync.Mutex
	filterGen uint64
}

// lastSend describes the request the delivery loop sent last (for the delivery statistics).
type lastSend struct {
	kind    string
	samples int
}

// Latest is the most recent data of every metric collector, merged into one sample. It feeds the topology and
// inventory views of the local UI; collectors run on different intervals, so each section has its own timestamp.
type Latest struct {
	Sample protocol.Sample `json:"sample"`
	// Sockets is the connections collector's output; it stays on this machine.
	Sockets     *collector.Sockets   `json:"sockets,omitempty"`
	CollectedAt map[string]time.Time `json:"collectedAt"`
}

// New prepares the engine and inserts missing collector settings with their defaults.
func New(ctx context.Context, st *store.Store, server string, log *slog.Logger) (*Engine, error) {
	e := &Engine{Store: st, Server: server, Collectors: collector.All(), Log: log, lastRun: map[string]time.Time{}}
	e.latest.CollectedAt = map[string]time.Time{}
	for _, c := range e.Collectors {
		if err := st.EnsureCollector(ctx, c.ID(), c.DefaultEnabled(), c.DefaultInterval()); err != nil {
			return nil, err
		}
	}
	return e, nil
}

// Run starts the sampling, inventory and delivery loops and blocks until ctx is cancelled.
func (e *Engine) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, loop := range []func(context.Context){e.sampleLoop, e.inventoryLoop, e.sendLoop} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			loop(ctx)
		}()
	}
	wg.Wait()
}

// ── Collection ──────────────────────────────────────────────────────────────

// sampleLoop takes a sample every 30 seconds. The first sample is taken after 5 seconds: CPU usage is computed
// since the previous reading, so it needs a meaningful interval at start-up.
func (e *Engine) sampleLoop(ctx context.Context) {
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		e.Sample(ctx)
		timer.Reset(sampleInterval)
	}
}

// Sample runs the collectors that are due, updates the history and events, and queues the sample. The local UI
// calls it too after a collector change, so the effect shows at once and the data is not lost.
func (e *Engine) Sample(ctx context.Context) {
	e.sampling.Lock()
	defer e.sampling.Unlock()
	sample := e.CollectSample(ctx, false)
	e.CollectLocal(ctx, false)
	e.recordHistory()
	e.watch(ctx)
	// Samples are queued only for an enrolled, unpaused agent. Standalone and paused agents keep their data on
	// the machine (the local UI still shows it).
	if sample != nil && e.delivering(ctx) {
		if body, err := json.Marshal(sample); err == nil {
			if err := e.Store.PushOutbox(ctx, outboxKind, body); err != nil {
				e.Log.Error("could not queue sample", "error", err)
			}
		}
	}
	if deleted, err := e.Store.PruneOutbox(ctx, outboxMaxAge, outboxMaxBytes); err != nil {
		e.Log.Error("could not prune the outbox", "error", err)
	} else if deleted > 0 {
		e.Log.Warn("outbox limit reached, oldest samples dropped", "count", deleted)
	}
}

// CollectSample runs the metric collectors that are due (all enabled ones when force is set); nil if nothing ran.
func (e *Engine) CollectSample(ctx context.Context, force bool) *protocol.Sample {
	sample := &protocol.Sample{At: time.Now().UTC().Truncate(time.Second)}
	result := &collector.Result{Sample: sample}
	if !e.runCollectors(ctx, collector.KindMetric, force, result) {
		return nil
	}
	return sample
}

// CollectLocal runs the collectors whose data stays on this machine (the connection map).
func (e *Engine) CollectLocal(ctx context.Context, force bool) {
	result := &collector.Result{Sample: &protocol.Sample{At: time.Now().UTC().Truncate(time.Second)}}
	e.runCollectors(ctx, collector.KindLocal, force, result)
}

// inventoryLoop checks every minute whether an inventory collector is due (host hourly, packages every 6 hours).
// When something changed the inventory is marked pending and the delivery loop sends it with its next request.
func (e *Engine) inventoryLoop(ctx context.Context) {
	ticker := time.NewTicker(inventoryInterval)
	defer ticker.Stop()
	for {
		e.CollectInventory(ctx, false)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// CollectInventory runs the inventory collectors and stores the result as the latest inventory.
//
// Runs are serialized: the loop and the forced runs of the local UI never collect at the same time, so an older,
// slower run cannot overwrite a newer result. A package list collected while the privacy patterns changed is
// dropped instead of stored, since it may still hold packages that are now excluded; the run the change started
// collects it again.
func (e *Engine) CollectInventory(ctx context.Context, force bool) {
	e.inventory.Lock()
	defer e.inventory.Unlock()
	e.filterMu.Lock()
	generation := e.filterGen
	env := &collector.Env{Filters: LoadFilters(ctx, e.Store)}
	e.filterMu.Unlock()
	result := &collector.Result{}
	if !e.runCollectorsWith(ctx, collector.KindInventory, force, env, result) {
		return
	}
	if result.Host != nil {
		result.Host.DisplayName = e.Store.Setting(ctx, KeyDisplayName, "")
		if data, err := json.Marshal(result.Host); err == nil {
			previous := e.Store.Setting(ctx, keyHost, "")
			_ = e.Store.SetSetting(ctx, keyHost, string(data))
			if previous != string(data) {
				e.markInventoryPending(ctx)
			}
		}
	}
	if result.Packages != nil {
		// The check and the write happen under filterMu, so SetFilters cannot slip in between them.
		e.filterMu.Lock()
		defer e.filterMu.Unlock()
		if e.filterGen != generation {
			e.mu.Lock()
			delete(e.lastRun, packagesCollector)
			e.mu.Unlock()
			return
		}
		if data, err := json.Marshal(result.Packages); err == nil {
			_ = e.Store.SetSetting(ctx, keyPackages, string(data))
			if state, err := e.Store.PackageState(ctx); err != nil || state.Hash != protocol.PackageHash(result.Packages.Items) {
				e.markInventoryPending(ctx)
			}
		}
	}
}

// packagesCollector is the ID of the collector whose output the package privacy patterns filter.
const packagesCollector = "packages"

// SetFilters stores the privacy patterns. An inventory run that started before the change will not store its
// package list (see CollectInventory); the caller collects the inventory again afterwards.
func (e *Engine) SetFilters(ctx context.Context, filters collector.Filters) error {
	e.filterMu.Lock()
	defer e.filterMu.Unlock()
	e.filterGen++
	for key, values := range map[string][]string{KeyPrivacyMounts: filters.Mounts, KeyPrivacyInterfaces: filters.Interfaces, KeyPrivacyPackages: filters.Packages} {
		if err := e.Store.SetSetting(ctx, key, strings.Join(SplitLines(strings.Join(values, "\n")), "\n")); err != nil {
			return err
		}
	}
	return nil
}

// markInventoryPending asks the delivery loop to send the inventory. The value is new every time, so an inventory
// that was already on its way when this change happened does not clear the request (see sendInventory).
func (e *Engine) markInventoryPending(ctx context.Context) {
	_ = e.Store.SetSetting(ctx, keyPending, strconv.FormatInt(time.Now().UnixNano(), 10))
}

// runCollectors runs the due collectors of one kind and stores their states; true if at least one produced data.
func (e *Engine) runCollectors(ctx context.Context, kind collector.Kind, force bool, result *collector.Result) bool {
	return e.runCollectorsWith(ctx, kind, force, &collector.Env{Filters: LoadFilters(ctx, e.Store)}, result)
}

// runCollectorsWith is runCollectors with the privacy patterns already read.
func (e *Engine) runCollectorsWith(ctx context.Context, kind collector.Kind, force bool, env *collector.Env, result *collector.Result) bool {
	configs, err := e.Store.Collectors(ctx)
	if err != nil {
		e.Log.Error("could not read collector settings", "error", err)
		return false
	}
	produced := false
	for _, c := range e.Collectors {
		if c.Kind() != kind {
			continue
		}
		config := configs[c.ID()]
		if !config.Enabled {
			if config.State != collector.StateDisabled {
				_ = e.Store.SetCollectorState(ctx, c.ID(), collector.StateDisabled, nil)
				e.forget(c.ID())
			}
			continue
		}
		e.mu.Lock()
		due := force || time.Since(e.lastRun[c.ID()]) >= config.Interval-time.Second
		if due {
			e.lastRun[c.ID()] = time.Now()
		}
		e.mu.Unlock()
		if !due {
			continue
		}
		collectCtx, cancel := context.WithTimeout(ctx, collectTimeout)
		err := safeCollect(collectCtx, c, env, result)
		cancel()
		state, reason := collector.StateOf(err)
		if state != collector.StateOK && state != config.State {
			e.Log.Warn("collector could not collect", "collector", c.ID(), "state", state, "reason", reason.Error())
		}
		_ = e.Store.SetCollectorState(ctx, c.ID(), state, reason)
		if err == nil {
			produced = true
			if kind != collector.KindInventory {
				e.remember(c.ID(), result)
			}
		}
	}
	return produced
}

// remember copies one collector's section of a fresh result into the latest view.
func (e *Engine) remember(id string, result *collector.Result) {
	e.mu.Lock()
	defer e.mu.Unlock()
	sample := result.Sample
	latest := &e.latest.Sample
	switch id {
	case "connections":
		e.latest.Sockets = result.Sockets
	case "cpu":
		latest.CPU = sample.CPU
	case "memory":
		latest.Memory = sample.Memory
	case "disk":
		latest.Disks = sample.Disks
	case "network":
		latest.Network = sample.Network
	case "services":
		latest.Services = sample.Services
	case "containers":
		latest.Containers = sample.Containers
	case "processes":
		latest.Processes = sample.Processes
	case "diskHealth":
		latest.DiskHealth = sample.DiskHealth
	}
	latest.At = sample.At
	e.latest.CollectedAt[id] = sample.At
}

// forget drops a disabled collector's data from the latest view, so the UI does not show stale data.
func (e *Engine) forget(id string) {
	e.remember(id, &collector.Result{Sample: &protocol.Sample{At: time.Now().UTC().Truncate(time.Second)}})
	e.mu.Lock()
	delete(e.latest.CollectedAt, id)
	e.mu.Unlock()
}

// LatestSample returns a copy of the latest view.
func (e *Engine) LatestSample() Latest {
	e.mu.Lock()
	defer e.mu.Unlock()
	copy := Latest{Sample: e.latest.Sample, Sockets: e.latest.Sockets, CollectedAt: map[string]time.Time{}}
	for id, at := range e.latest.CollectedAt {
		copy.CollectedAt[id] = at
	}
	return copy
}

// Host returns the latest host information, or nil before the first inventory run.
func (e *Engine) Host(ctx context.Context) *protocol.Host {
	data := e.Store.Setting(ctx, keyHost, "")
	if data == "" {
		return nil
	}
	var host protocol.Host
	if json.Unmarshal([]byte(data), &host) != nil {
		return nil
	}
	return &host
}

// Packages returns the latest package list, or nil before the first inventory run.
func (e *Engine) Packages(ctx context.Context) *collector.PackageList {
	data := e.Store.Setting(ctx, keyPackages, "")
	if data == "" {
		return nil
	}
	var list collector.PackageList
	if json.Unmarshal([]byte(data), &list) != nil {
		return nil
	}
	return &list
}

// safeCollect turns an unexpected panic in a collector into an error; one collector cannot bring the agent down.
func safeCollect(ctx context.Context, c collector.Collector, env *collector.Env, result *collector.Result) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = collector.Denied("reason.panicked")
		}
	}()
	return c.Collect(ctx, env, result)
}

// delivering reports whether samples should be queued: the agent is enrolled, not revoked and not paused.
func (e *Engine) delivering(ctx context.Context) bool {
	identity, err := e.Store.Identity(ctx)
	return err == nil && !identity.Revoked && !Paused(ctx, e.Store)
}

// ── Delivery ────────────────────────────────────────────────────────────────

// sendLoop is the only loop that talks to the server. A request never starts before the previous one finished, and
// at least 30 seconds pass between two requests (server rule). The time of the last request is persisted, so a
// restarted agent keeps waiting too.
func (e *Engine) sendLoop(ctx context.Context) {
	next := time.Now()
	if last, err := time.Parse(time.RFC3339Nano, e.Store.Setting(ctx, keyLastRequestAt, "")); err == nil {
		// A time in the future comes from a clock that was wrong when it was stored: wait one interval, not days.
		if last.Before(next) {
			next = last
		}
		next = next.Add(protocol.MinRequestInterval + time.Second)
	}
	failures := 0
	clients := clientCache{}
	for {
		if wait := time.Until(next); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		} else if ctx.Err() != nil {
			return
		}
		// The identity is read under the delivery lock and the outcome recorded before it is released: a disconnect
		// waiting for the lock must not be followed by a request signed with the deleted key.
		e.sending.Lock()
		identity, err := e.Store.Identity(ctx)
		if err != nil || identity.Revoked || Paused(ctx, e.Store) {
			e.sending.Unlock()
			// Standalone, revoked or paused: check again later (the local UI can connect or resume at any time).
			next = time.Now().Add(5 * time.Second)
			continue
		}
		client := clients.forIdentity(e.Server, identity)
		err = e.SendOnce(ctx, client)
		finished := time.Now()
		_ = e.Store.SetSetting(ctx, keyLastRequestAt, finished.UTC().Format(time.RFC3339Nano))
		e.recordDelivery(ctx, client, err, finished)
		next = e.nextAttempt(ctx, err, finished, &failures)
		e.sending.Unlock()
	}
}

// clientCache keeps one client per identity, so its connection to the server stays alive between requests.
type clientCache struct {
	key    string
	client *transport.Client
}

// forIdentity returns the client that signs with this identity. The cache key is the agent ID together with the
// public key and the enrollment time: the server keeps the agent ID when a machine enrolls again, so after a
// disconnect and a new connection the ID alone would keep signing with the deleted private key (401 until restart).
func (c *clientCache) forIdentity(server string, identity *store.Identity) *transport.Client {
	key := identity.AgentID + "\x00" + identity.PublicKey + "\x00" + identity.EnrolledAt.UTC().Format(time.RFC3339Nano)
	if c.client == nil || c.key != key {
		c.client, c.key = transport.New(server).WithIdentity(identity.AgentID, identity.PrivateKey), key
	}
	return c.client
}

// nextAttempt decides when the next request goes out and records the outcome.
func (e *Engine) nextAttempt(ctx context.Context, err error, finished time.Time, failures *int) time.Time {
	var tooSoon *transport.TooSoonError
	switch {
	case err == nil:
		*failures = 0
		_ = e.Store.SetSetting(ctx, keyLastSuccessAt, finished.UTC().Format(time.RFC3339Nano))
		_ = e.Store.SetSetting(ctx, keyLastError, "")
		// A little random jitter keeps agents that started together from hitting the server in the same second.
		return finished.Add(protocol.MinRequestInterval + time.Duration(rand.IntN(3000))*time.Millisecond)
	case errors.As(err, &tooSoon):
		return finished.Add(tooSoon.RetryAfter + time.Second)
	case errors.Is(err, transport.ErrRevoked):
		e.Log.Error("agent was revoked in the panel; delivery stopped")
		_ = e.Store.MarkRevoked(ctx)
		e.recordError(ctx, err)
		return finished.Add(protocol.MinRequestInterval)
	case errors.Is(err, transport.ErrUnauthorized), errors.Is(err, transport.ErrClockSkew):
		e.Log.Error("server rejected the request", "error", err)
		e.recordError(ctx, err)
		return finished.Add(authRetryDelay)
	case errors.Is(err, transport.ErrIPDenied):
		// The token's allowed IP list is edited in the panel and applies at once, so this is not final: the queue is
		// kept (and keeps filling) and the agent tries again after the same pause as an authentication failure.
		e.Log.Error("server does not accept this machine's IP address; allow it on the token in the panel", "error", err)
		e.recordError(ctx, err)
		return finished.Add(authRetryDelay)
	default:
		*failures++
		e.Log.Warn("delivery failed; will retry", "error", err, "attempt", *failures)
		e.recordError(ctx, err)
		return finished.Add(backoff(*failures))
	}
}

// backoff is the wait after consecutive failures: 30 s, 60 s, 2 min, 4 min, then 5 min, with ±20% jitter.
// It never drops below 30 seconds: the server may have received a request whose response got lost.
func backoff(failures int) time.Duration {
	delay := protocol.MinRequestInterval << min(failures-1, 4)
	if delay > maxBackoff {
		delay = maxBackoff
	}
	jitter := time.Duration(rand.Int64N(int64(delay) / 5))
	return delay + jitter
}

// recordError stores the last error as a catalog message for the local UI and the status command.
func (e *Engine) recordError(ctx context.Context, err error) {
	data, _ := json.Marshal(transport.Describe(err))
	_ = e.Store.SetSetting(ctx, keyLastError, string(data))
	_ = e.Store.SetSetting(ctx, keyLastErrorAt, time.Now().UTC().Format(time.RFC3339Nano))
}

// SendOnce sends the next single request: the pending inventory if there is one, otherwise the queued samples.
// After a failed inventory the samples go first once, so the two take turns until the inventory is accepted.
func (e *Engine) SendOnce(ctx context.Context, client *transport.Client) error {
	if pending := e.Store.Setting(ctx, keyPending, ""); pending != "" && !e.inventoryFailed {
		request, snapshot, ok := e.BuildInventory(ctx)
		if ok {
			err := e.sendInventory(ctx, client, request, snapshot, pending)
			e.inventoryFailed = err != nil
			return err
		}
		_ = e.Store.ClearSettingIf(ctx, keyPending, pending)
	}
	e.inventoryFailed = false
	request, ids, err := e.BuildReport(ctx)
	if err != nil {
		return err
	}
	e.mu.Lock()
	e.lastSend = lastSend{kind: "report", samples: len(request.Samples)}
	e.mu.Unlock()
	_, err = client.Report(ctx, *request)
	var httpErr *transport.HTTPError
	switch {
	case err == nil:
		return e.Store.DeleteOutbox(ctx, ids)
	case errors.As(err, &httpErr) && httpErr.Permanent():
		// Samples the server rejected are dropped; resending them would block the queue forever. The rejection is
		// still returned: it is a failure in the statistics and the last error, not a delivery.
		e.Log.Error("server rejected the samples; batch dropped", "code", httpErr.Code, "count", len(ids))
		if deleteErr := e.Store.DeleteOutbox(ctx, ids); deleteErr != nil {
			return deleteErr
		}
		return err
	default:
		_ = e.Store.MarkOutboxAttempt(ctx, ids)
		return err
	}
}

// BuildReport builds the next report from the queue (at most 500 samples / 1 MB).
func (e *Engine) BuildReport(ctx context.Context) (*protocol.ReportRequest, []int64, error) {
	items, err := e.Store.PeekOutbox(ctx, outboxKind, protocol.MaxSamplesPerReport, protocol.MaxReportBytes-64*1024)
	if err != nil {
		return nil, nil, err
	}
	request := &protocol.ReportRequest{Samples: []protocol.Sample{}, Collectors: e.CollectorStates(ctx)}
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
		var sample protocol.Sample
		if json.Unmarshal(item.Body, &sample) == nil {
			request.Samples = append(request.Samples, sample)
		}
	}
	return request, ids, nil
}

// CollectorStates returns the collectors' last states in report form (reasons in English).
func (e *Engine) CollectorStates(ctx context.Context) []protocol.CollectorState {
	configs, _ := e.Store.Collectors(ctx)
	states := []protocol.CollectorState{}
	for _, c := range e.Collectors {
		config, ok := configs[c.ID()]
		// Local collectors are unknown to the server, which rejects reports naming them.
		if !ok || config.State == "" || c.Kind() == collector.KindLocal {
			continue
		}
		state := protocol.CollectorState{ID: c.ID(), State: config.State}
		if config.Reason != nil {
			state.Reason = config.Reason.Error()
		}
		states = append(states, state)
	}
	return states
}

// InventoryPending reports whether an inventory is waiting to be sent.
func (e *Engine) InventoryPending(ctx context.Context) bool {
	return e.Store.Setting(ctx, keyPending, "") != ""
}

// BuildInventory builds the request from the latest inventory. The package list is compared with the last accepted
// one and only the difference is sent; the full list goes out on the first run or when the server asked for it.
// ok is false when there is nothing to send.
func (e *Engine) BuildInventory(ctx context.Context) (*protocol.InventoryRequest, *collector.PackageList, bool) {
	request := &protocol.InventoryRequest{Host: e.Host(ctx)}
	snapshot := e.Packages(ctx)
	if snapshot != nil {
		hash := protocol.PackageHash(snapshot.Items)
		state, err := e.Store.PackageState(ctx)
		full := e.Store.Setting(ctx, keyFullPackages, "") == "1" || err != nil
		switch {
		case full:
			request.Packages = &protocol.Packages{Manager: snapshot.Manager, Hash: hash, Full: true, Added: protocol.FullPackages(snapshot.Items), Removed: []protocol.Package{}, Changed: []protocol.PackageChange{}}
		case state.Hash != hash:
			previous := map[string]string{}
			_ = json.Unmarshal([]byte(state.Packages), &previous)
			added, removed, changed := protocol.DiffPackages(previous, snapshot.Items)
			request.Packages = &protocol.Packages{Manager: snapshot.Manager, Hash: hash, Added: added, Removed: removed, Changed: changed}
		}
	}
	return request, snapshot, request.Host != nil || request.Packages != nil
}

// sendInventory sends the inventory; once accepted, the sent package list becomes the "last accepted" list. pending
// is the request it answers: a newer one, made while this inventory was on its way, stays pending.
func (e *Engine) sendInventory(ctx context.Context, client *transport.Client, request *protocol.InventoryRequest, snapshot *collector.PackageList, pending string) error {
	e.mu.Lock()
	e.lastSend = lastSend{kind: "inventory"}
	e.mu.Unlock()
	response, err := client.Inventory(ctx, *request)
	var httpErr *transport.HTTPError
	if errors.As(err, &httpErr) && httpErr.Permanent() {
		e.Log.Error("server rejected the inventory; the next one sends the full list", "code", httpErr.Code)
		_ = e.Store.SetSetting(ctx, keyFullPackages, "1")
		_ = e.Store.ClearSettingIf(ctx, keyPending, pending)
		return err
	}
	if err != nil {
		return err
	}
	if request.Packages != nil && snapshot != nil {
		if response.ResyncPackages {
			// The server's list drifted from ours (data loss, for example); the next inventory sends everything.
			e.Log.Info("server asked for the full package list")
			_ = e.Store.SetSetting(ctx, keyFullPackages, "1")
			return nil
		}
		items, _ := json.Marshal(snapshot.Items)
		if err := e.Store.SavePackageState(ctx, snapshot.Manager, request.Packages.Hash, string(items)); err != nil {
			return err
		}
		_ = e.Store.SetSetting(ctx, keyFullPackages, "")
	}
	return e.Store.ClearSettingIf(ctx, keyPending, pending)
}

// ── Status ──────────────────────────────────────────────────────────────────

// Status is the summary shown by the local UI and the status command.
type Status struct {
	Enrolled        bool          `json:"enrolled"`
	Revoked         bool          `json:"revoked"`
	AgentID         string        `json:"agentId"`
	EnvironmentID   string        `json:"environmentId"`
	EnvironmentName string        `json:"environmentName"`
	Server          string        `json:"server"`
	EnrolledAt      time.Time     `json:"enrolledAt"`
	LastSuccessAt   time.Time     `json:"lastSuccessAt"`
	LastRequestAt   time.Time     `json:"lastRequestAt"`
	LastError       *i18n.Message `json:"-"`
	LastErrorAt     time.Time     `json:"lastErrorAt"`
	QueueCount      int           `json:"queueCount"`
	QueueBytes      int64         `json:"queueBytes"`
	PendingInv      bool          `json:"pendingInventory"`
	Paused          bool          `json:"paused"`
	Delivery        Delivery      `json:"delivery"`
	DisplayName     string        `json:"displayName"`
}

// ReadStatus reads the status from the database, so a separate CLI process sees what the running service sees.
func ReadStatus(ctx context.Context, st *store.Store) Status {
	status := Status{}
	if identity, err := st.Identity(ctx); err == nil {
		status.Enrolled, status.Revoked = true, identity.Revoked
		status.AgentID, status.EnvironmentID, status.Server, status.EnrolledAt = identity.AgentID, identity.EnvironmentID, identity.Server, identity.EnrolledAt
	}
	parse := func(key string) time.Time {
		t, _ := time.Parse(time.RFC3339Nano, st.Setting(ctx, key, ""))
		return t
	}
	status.EnvironmentName = st.Setting(ctx, keyEnvironmentName, "")
	status.LastSuccessAt, status.LastRequestAt, status.LastErrorAt = parse(keyLastSuccessAt), parse(keyLastRequestAt), parse(keyLastErrorAt)
	if data := st.Setting(ctx, keyLastError, ""); data != "" {
		var message i18n.Message
		if json.Unmarshal([]byte(data), &message) == nil && message.Key != "" {
			status.LastError = &message
		} else {
			status.LastError = i18n.New("error.generic", "detail", data)
		}
	}
	status.QueueCount, status.QueueBytes, _ = st.OutboxStats(ctx)
	status.PendingInv = st.Setting(ctx, keyPending, "") != ""
	status.Paused = status.Enrolled && Paused(ctx, st)
	status.Delivery = readDelivery(ctx, st)
	status.DisplayName = st.Setting(ctx, KeyDisplayName, "")
	return status
}
