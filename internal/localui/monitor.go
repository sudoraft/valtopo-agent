package localui

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/store"
)

// This file holds the local event log API. Events stay on this machine and are never sent.

// eventView is one event in the reader's language.
type eventView struct {
	ID       int64     `json:"id"`
	At       time.Time `json:"at"`
	Severity string    `json:"severity"`
	Kind     string    `json:"kind"`
	Subject  string    `json:"subject"`
	Message  string    `json:"message"`
}

// eventViews localizes stored events.
func eventViews(events []store.Event, lang string) []eventView {
	views := make([]eventView, 0, len(events))
	for _, event := range events {
		view := eventView{ID: event.ID, At: event.At, Severity: event.Severity, Kind: event.Kind, Subject: event.Subject}
		if event.Message != nil {
			view.Message = event.Message.In(lang)
		}
		views = append(views, view)
	}
	return views
}

// getEvents returns events from newest to oldest: ?limit= (1–500), ?before= (an event ID, for paging) and
// ?severity=warning,critical.
func (s *Server) getEvents(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	limit, _ := strconv.Atoi(query.Get("limit"))
	if limit < 1 || limit > 500 {
		limit = 200
	}
	before, _ := strconv.ParseInt(query.Get("before"), 10, 64)
	severities := []string{}
	for _, value := range strings.Split(query.Get("severity"), ",") {
		if value == "info" || value == "warning" || value == "critical" {
			severities = append(severities, value)
		}
	}
	events, err := s.Store.Events(r.Context(), limit, before, severities...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "")
		return
	}
	counts, _ := s.Store.EventCounts(r.Context(), time.Now().Add(-24*time.Hour))
	writeJSON(w, http.StatusOK, map[string]any{"items": eventViews(events, languageOf(r)), "counts24h": counts, "more": len(events) == limit})
}

// monitorSummary is the part of the snapshot the overview and the header use: the latest events and the counts of
// the last 24 hours.
func (s *Server) monitorSummary(ctx context.Context, lang string) map[string]any {
	events, _ := s.Store.Events(ctx, 6, 0)
	counts, _ := s.Store.EventCounts(ctx, time.Now().Add(-24*time.Hour))
	if counts == nil {
		counts = map[string]int{}
	}
	return map[string]any{"events": eventViews(events, lang), "eventCounts24h": counts}
}
