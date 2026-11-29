package engine

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/store"
	"github.com/sudoraft/valtopo-agent/internal/transport"
)

// Delivery holds counters about what this enrollment sent to Valtopo. Only totals are kept (no log of past
// deliveries); they start over with every new enrollment and are cleared on disconnect.
type Delivery struct {
	Since       time.Time `json:"since"`
	Requests    int       `json:"requests"`
	Succeeded   int       `json:"succeeded"`
	Failed      int       `json:"failed"`
	Deferred    int       `json:"deferred"`
	Reports     int       `json:"reports"`
	Inventories int       `json:"inventories"`
	Samples     int       `json:"samples"`
	Bytes       int64     `json:"bytes"`
	LastBytes   int       `json:"lastBytes"`
	LastKind    string    `json:"lastKind"`
	LastAt      time.Time `json:"lastAt"`
	LastOutcome string    `json:"lastOutcome"`
}

// readDelivery reads the counters (zero values before the first request).
func readDelivery(ctx context.Context, st *store.Store) Delivery {
	var delivery Delivery
	_ = json.Unmarshal([]byte(st.Setting(ctx, keyDelivery, "{}")), &delivery)
	return delivery
}

// recordDelivery adds one request to the counters. A "too soon" answer (429) is counted as deferred, not as a
// failure: the request is simply retried after the server's 30-second slot.
func (e *Engine) recordDelivery(ctx context.Context, client *transport.Client, err error, at time.Time) {
	e.mu.Lock()
	sent := e.lastSend
	e.mu.Unlock()
	delivery := readDelivery(ctx, e.Store)
	if delivery.Since.IsZero() {
		delivery.Since = at.UTC()
	}
	delivery.Requests++
	delivery.Bytes += int64(client.LastRequestBytes())
	delivery.LastBytes, delivery.LastKind, delivery.LastAt = client.LastRequestBytes(), sent.kind, at.UTC()
	var tooSoon *transport.TooSoonError
	switch {
	case err == nil:
		delivery.Succeeded++
		delivery.LastOutcome = "ok"
		if sent.kind == "inventory" {
			delivery.Inventories++
		} else {
			delivery.Reports++
			delivery.Samples += sent.samples
		}
	case errors.As(err, &tooSoon):
		delivery.Deferred++
		delivery.LastOutcome = "deferred"
	default:
		delivery.Failed++
		delivery.LastOutcome = "failed"
	}
	data, _ := json.Marshal(delivery)
	_ = e.Store.SetSetting(ctx, keyDelivery, string(data))
}
