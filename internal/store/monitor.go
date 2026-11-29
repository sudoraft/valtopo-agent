package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/i18n"
)

// Retention of the local event log. It lives in the database only and is never sent.
const (
	eventKeep   = 5000
	eventMaxAge = 30 * 24 * time.Hour
)

// stamp is the fixed-width timestamp of the events table, so that text comparison in SQL orders correctly.
func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// encodeMessage stores a catalog message as JSON (empty for nil).
func encodeMessage(message *i18n.Message) string {
	if message == nil {
		return ""
	}
	data, _ := json.Marshal(message)
	return string(data)
}

// decodeMessage reads a stored catalog message (nil when empty or invalid).
func decodeMessage(value string) *i18n.Message {
	if value == "" {
		return nil
	}
	var message i18n.Message
	if json.Unmarshal([]byte(value), &message) != nil || message.Key == "" {
		return nil
	}
	return &message
}

// ── Events ───────────────────────────────────────────────────────────────────

// Event is one entry of the local event log: something changed on the machine (a container stopped, a port opened,
// a disk filled up …). The message is a catalog key, so the UI shows it in the reader's language.
type Event struct {
	ID       int64
	At       time.Time
	Severity string
	Kind     string
	Subject  string
	Message  *i18n.Message
}

// AddEvent appends an event and drops entries beyond the newest 5000 or older than 30 days.
func (s *Store) AddEvent(ctx context.Context, event Event) error {
	if event.At.IsZero() {
		event.At = time.Now()
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO events (at, severity, kind, subject, message) VALUES (?, ?, ?, ?, ?)",
		stamp(event.At), event.Severity, event.Kind, event.Subject, encodeMessage(event.Message)); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM events WHERE at < ? OR id <= (SELECT id FROM events ORDER BY id DESC LIMIT 1 OFFSET ?)",
		stamp(time.Now().Add(-eventMaxAge)), eventKeep)
	return err
}

// Events returns events from newest to oldest: at most limit, older than beforeID when it is set, and only of the
// given severities when any are given.
func (s *Store) Events(ctx context.Context, limit int, beforeID int64, severities ...string) ([]Event, error) {
	query := "SELECT id, at, severity, kind, subject, message FROM events WHERE 1 = 1"
	args := []any{}
	if beforeID > 0 {
		query += " AND id < ?"
		args = append(args, beforeID)
	}
	if len(severities) > 0 {
		query += " AND severity IN (?" + repeat(", ?", len(severities)-1) + ")"
		for _, severity := range severities {
			args = append(args, severity)
		}
	}
	query += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []Event{}
	for rows.Next() {
		var event Event
		var at sql.NullString
		var message string
		if err := rows.Scan(&event.ID, &at, &event.Severity, &event.Kind, &event.Subject, &message); err != nil {
			return nil, err
		}
		event.At, event.Message = parseTime(at), decodeMessage(message)
		events = append(events, event)
	}
	return events, rows.Err()
}

// EventCounts counts events per severity since a moment.
func (s *Store) EventCounts(ctx context.Context, since time.Time) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT severity, COUNT(*) FROM events WHERE at >= ? GROUP BY severity", stamp(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var severity string
		var count int
		if err := rows.Scan(&severity, &count); err != nil {
			return nil, err
		}
		counts[severity] = count
	}
	return counts, rows.Err()
}

// repeat repeats text count times.
func repeat(text string, count int) string {
	result := ""
	for range count {
		result += text
	}
	return result
}
