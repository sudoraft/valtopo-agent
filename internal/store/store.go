// Package store is the agent's local SQLite database: settings, identity, administrator, collectors, the outbox,
// package state and the audit log. It uses a pure Go driver (modernc.org/sqlite), so cgo is not needed.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/i18n"
	_ "modernc.org/sqlite"
)

// ErrNotFound reports that the requested record does not exist.
var ErrNotFound = errors.New("record not found")

// Store is the database connection.
type Store struct {
	db *sql.DB
}

// schema holds the versioned migrations; each entry runs once, in order (tracked with PRAGMA user_version).
var schema = []string{
	`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
	CREATE TABLE identity (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		agent_id TEXT NOT NULL,
		environment_id TEXT NOT NULL,
		private_key BLOB NOT NULL,
		public_key TEXT NOT NULL,
		server TEXT NOT NULL,
		enrolled_at TEXT NOT NULL,
		revoked INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE admin (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		username TEXT NOT NULL,
		password_hash TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		last_login TEXT
	);
	CREATE TABLE collectors (
		id TEXT PRIMARY KEY,
		enabled INTEGER NOT NULL,
		interval_sec INTEGER NOT NULL,
		state TEXT NOT NULL DEFAULT '',
		reason TEXT NOT NULL DEFAULT '',
		checked_at TEXT
	);
	CREATE TABLE outbox (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		kind TEXT NOT NULL,
		body BLOB NOT NULL,
		size INTEGER NOT NULL,
		created_at TEXT NOT NULL,
		attempts INTEGER NOT NULL DEFAULT 0
	);
	CREATE INDEX outbox_created ON outbox (created_at);
	CREATE TABLE package_state (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		manager TEXT NOT NULL,
		hash TEXT NOT NULL,
		packages TEXT NOT NULL,
		sent_at TEXT NOT NULL
	);
	CREATE TABLE audit_log (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		at TEXT NOT NULL,
		actor TEXT NOT NULL,
		action TEXT NOT NULL,
		detail TEXT NOT NULL DEFAULT ''
	);`,
	// Version 2: the collector reason is also stored as a catalog message so the UI can show it in any language.
	`ALTER TABLE collectors ADD COLUMN reason_json TEXT NOT NULL DEFAULT '';`,
	// Version 3: the local event log (local UI only, never sent).
	`CREATE TABLE events (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		at TEXT NOT NULL,
		severity TEXT NOT NULL,
		kind TEXT NOT NULL,
		subject TEXT NOT NULL DEFAULT '',
		message TEXT NOT NULL
	);
	CREATE INDEX events_at ON events (at);`,
}

// Open opens (or creates) the database and applies migrations. The directory is created with mode 0700 and the
// file with 0600: the database holds the private key and the password hash.
//
// CLI commands run as root open a database inside a directory the service account owns, so a planted link must not
// make them create or write a file elsewhere: the database and SQLite's -wal and -shm files must be regular files
// with a single link, a missing database is created with O_EXCL|O_NOFOLLOW, and SQLite itself never creates it
// (mode=rw). After opening, the path must still name the file that was checked.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	checked, err := openDatabaseFile(path)
	if err != nil {
		return nil, err
	}
	defer checked.Close()
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := checkExisting(path + suffix); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=rw&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	// SQLite has a single writer; one connection avoids "database is locked" errors.
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	if err := sameFile(path, checked); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// openDatabaseFile opens the database file without following links, creating it (0600) when it is missing.
func openDatabaseFile(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL|noFollow, 0o600)
	if errors.Is(err, os.ErrExist) {
		if err := checkExisting(path); err != nil {
			return nil, err
		}
		file, err = os.OpenFile(path, os.O_RDWR|noFollow, 0)
	}
	if err != nil {
		return nil, err
	}
	if err := checkRegular(path, file); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

// checkExisting refuses an existing entry that is not a regular file with a single link; a missing one is fine.
func checkExisting(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return checkInfo(path, info)
}

// checkRegular checks the file behind an open descriptor.
func checkRegular(path string, file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	return checkInfo(path, info)
}

// checkInfo refuses links, special files and files with more than one hard link (it could be a link to a system file).
func checkInfo(path string, info os.FileInfo) error {
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file; refusing to open it", path)
	}
	if linkCount(info) > 1 {
		return fmt.Errorf("%s has more than one hard link; refusing to open it", path)
	}
	return nil
}

// sameFile checks that the path still names the file that was checked before SQLite opened it.
func sameFile(path string, checked *os.File) error {
	want, err := checked.Stat()
	if err != nil {
		return err
	}
	got, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !os.SameFile(want, got) {
		return fmt.Errorf("%s was replaced while it was opened; refusing to use it", path)
	}
	return checkExisting(path + "-wal")
}

// Close closes the connection.
func (s *Store) Close() error { return s.db.Close() }

// migrate applies the missing migrations in order.
func (s *Store) migrate(ctx context.Context) error {
	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	for i := version; i < len(schema); i++ {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, schema[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// now is the timestamp format stored in the database (UTC, RFC 3339).
func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

// parseTime parses a stored timestamp; empty values give the zero time.
func parseTime(value sql.NullString) time.Time {
	if !value.Valid || value.String == "" {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339Nano, value.String)
	return t
}

// ── Settings ────────────────────────────────────────────────────────────────

// Setting returns the value of key, or fallback when it is not set.
func (s *Store) Setting(ctx context.Context, key, fallback string) string {
	var value string
	if err := s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ?", key).Scan(&value); err != nil {
		return fallback
	}
	return value
}

// LookupSetting returns the value of key ("" when it is not set). Unlike Setting it reports read errors, for the
// settings where guessing wrong is not acceptable.
func (s *Store) LookupSetting(ctx context.Context, key string) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

// ClearSettingIf empties key only if it still holds value, so a change written in the meantime is kept.
func (s *Store) ClearSettingIf(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE settings SET value = '' WHERE key = ? AND value = ?", key, value)
	return err
}

// SetSetting stores the value of key.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", key, value)
	return err
}

// ── Identity ─────────────────────────────────────────────────────────────────

// Identity is the agent's identity on the server and its signing key.
type Identity struct {
	AgentID       string
	EnvironmentID string
	PrivateKey    []byte
	PublicKey     string
	Server        string
	EnrolledAt    time.Time
	Revoked       bool
}

// Identity returns the stored identity, or ErrNotFound when the agent is not enrolled.
func (s *Store) Identity(ctx context.Context) (*Identity, error) {
	var identity Identity
	var protected []byte
	var enrolledAt sql.NullString
	err := s.db.QueryRowContext(ctx, "SELECT agent_id, environment_id, private_key, public_key, server, enrolled_at, revoked FROM identity WHERE id = 1").
		Scan(&identity.AgentID, &identity.EnvironmentID, &protected, &identity.PublicKey, &identity.Server, &enrolledAt, &identity.Revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	key, err := unprotect(protected)
	if err != nil {
		return nil, fmt.Errorf("could not decrypt the private key: %w", err)
	}
	identity.PrivateKey = key
	identity.EnrolledAt = parseTime(enrolledAt)
	return &identity, nil
}

// SaveIdentity stores the identity, replacing any previous one. On Windows the private key is encrypted with DPAPI;
// elsewhere the file mode (0600) protects it.
func (s *Store) SaveIdentity(ctx context.Context, identity *Identity) error {
	protected, err := protect(identity.PrivateKey)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO identity (id, agent_id, environment_id, private_key, public_key, server, enrolled_at, revoked)
		VALUES (1, ?, ?, ?, ?, ?, ?, 0)
		ON CONFLICT (id) DO UPDATE SET agent_id = excluded.agent_id, environment_id = excluded.environment_id,
			private_key = excluded.private_key, public_key = excluded.public_key, server = excluded.server,
			enrolled_at = excluded.enrolled_at, revoked = 0`,
		identity.AgentID, identity.EnvironmentID, protected, identity.PublicKey, identity.Server, now())
	return err
}

// MarkRevoked records that the server revoked the agent; delivery stops.
func (s *Store) MarkRevoked(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "UPDATE identity SET revoked = 1 WHERE id = 1")
	return err
}

// DeleteIdentity removes the enrollment ("delete registration" in the local UI) together with the outbox and the
// package state.
func (s *Store) DeleteIdentity(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, statement := range []string{"DELETE FROM identity", "DELETE FROM outbox", "DELETE FROM package_state"} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ── Administrator ───────────────────────────────────────────────────────────────

// Admin is the local UI administrator.
type Admin struct {
	Username     string
	PasswordHash string
	UpdatedAt    time.Time
	LastLogin    time.Time
}

// Admin returns the administrator record, or ErrNotFound.
func (s *Store) Admin(ctx context.Context) (*Admin, error) {
	var admin Admin
	var updatedAt, lastLogin sql.NullString
	err := s.db.QueryRowContext(ctx, "SELECT username, password_hash, updated_at, last_login FROM admin WHERE id = 1").
		Scan(&admin.Username, &admin.PasswordHash, &updatedAt, &lastLogin)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	admin.UpdatedAt, admin.LastLogin = parseTime(updatedAt), parseTime(lastLogin)
	return &admin, nil
}

// SetAdminPassword stores the administrator password hash, creating the record if needed.
func (s *Store) SetAdminPassword(ctx context.Context, username, hash string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO admin (id, username, password_hash, updated_at) VALUES (1, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET username = excluded.username, password_hash = excluded.password_hash, updated_at = excluded.updated_at`,
		username, hash, now())
	return err
}

// TouchAdminLogin records the time of the last sign-in.
func (s *Store) TouchAdminLogin(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "UPDATE admin SET last_login = ? WHERE id = 1", now())
	return err
}

// ── Collectors ───────────────────────────────────────────────────────────

// CollectorConfig is a collector's on/off switch, interval and last result. Reason is nil when the state is ok.
type CollectorConfig struct {
	ID        string
	Enabled   bool
	Interval  time.Duration
	State     string
	Reason    *i18n.Message
	CheckedAt time.Time
}

// Collectors returns the stored collector settings keyed by ID.
func (s *Store) Collectors(ctx context.Context) (map[string]CollectorConfig, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, enabled, interval_sec, state, reason, reason_json, checked_at FROM collectors")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]CollectorConfig{}
	for rows.Next() {
		var config CollectorConfig
		var seconds int64
		var reason, reasonJSON string
		var checkedAt sql.NullString
		if err := rows.Scan(&config.ID, &config.Enabled, &seconds, &config.State, &reason, &reasonJSON, &checkedAt); err != nil {
			return nil, err
		}
		if reasonJSON != "" {
			var message i18n.Message
			if json.Unmarshal([]byte(reasonJSON), &message) == nil {
				config.Reason = &message
			}
		} else if reason != "" {
			config.Reason = i18n.New("reason.error", "detail", reason)
		}
		config.Interval = time.Duration(seconds) * time.Second
		config.CheckedAt = parseTime(checkedAt)
		result[config.ID] = config
	}
	return result, rows.Err()
}

// EnsureCollector inserts a collector with its defaults when it does not exist yet; existing rows are untouched.
func (s *Store) EnsureCollector(ctx context.Context, id string, enabled bool, interval time.Duration) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO collectors (id, enabled, interval_sec) VALUES (?, ?, ?) ON CONFLICT (id) DO NOTHING", id, enabled, int64(interval/time.Second))
	return err
}

// SetCollector stores a collector's switch and interval.
func (s *Store) SetCollector(ctx context.Context, id string, enabled bool, interval time.Duration) error {
	_, err := s.db.ExecContext(ctx, "UPDATE collectors SET enabled = ?, interval_sec = ? WHERE id = ?", enabled, int64(interval/time.Second), id)
	return err
}

// SetCollectorState stores a collector's last result: the English reason (sent to the server) and the catalog message.
func (s *Store) SetCollectorState(ctx context.Context, id, state string, reason *i18n.Message) error {
	text, encoded := "", ""
	if reason != nil {
		text = reason.Error()
		data, _ := json.Marshal(reason)
		encoded = string(data)
	}
	_, err := s.db.ExecContext(ctx, "UPDATE collectors SET state = ?, reason = ?, reason_json = ?, checked_at = ? WHERE id = ?", state, text, encoded, now(), id)
	return err
}

// ── Outbox ───────────────────────────────────────────────────────

// OutboxItem is a record waiting to be sent.
type OutboxItem struct {
	ID        int64
	Kind      string
	Body      []byte
	CreatedAt time.Time
	Attempts  int
}

// PushOutbox appends a record to the outbox.
func (s *Store) PushOutbox(ctx context.Context, kind string, body []byte) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO outbox (kind, body, size, created_at) VALUES (?, ?, ?, ?)", kind, body, len(body), now())
	return err
}

// PeekOutbox returns up to limit of the oldest records whose total size stays within maxBytes.
func (s *Store) PeekOutbox(ctx context.Context, kind string, limit, maxBytes int) ([]OutboxItem, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, kind, body, created_at, attempts FROM outbox WHERE kind = ? ORDER BY id LIMIT ?", kind, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []OutboxItem{}
	total := 0
	for rows.Next() {
		var item OutboxItem
		var createdAt sql.NullString
		if err := rows.Scan(&item.ID, &item.Kind, &item.Body, &createdAt, &item.Attempts); err != nil {
			return nil, err
		}
		if total+len(item.Body) > maxBytes && len(items) > 0 {
			break
		}
		total += len(item.Body)
		item.CreatedAt = parseTime(createdAt)
		items = append(items, item)
	}
	return items, rows.Err()
}

// DeleteOutbox removes delivered records.
func (s *Store) DeleteOutbox(ctx context.Context, ids []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, "DELETE FROM outbox WHERE id = ?", id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MarkOutboxAttempt increments the attempt counter of records that could not be delivered.
func (s *Store) MarkOutboxAttempt(ctx context.Context, ids []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, "UPDATE outbox SET attempts = attempts + 1 WHERE id = ?", id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// OutboxStats returns the number of queued records and their total size.
func (s *Store) OutboxStats(ctx context.Context) (count int, bytes int64, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT COUNT(*), COALESCE(SUM(size), 0) FROM outbox").Scan(&count, &bytes)
	return count, bytes, err
}

// PruneOutbox deletes records older than maxAge and, while the total exceeds maxBytes, the oldest ones.
func (s *Store) PruneOutbox(ctx context.Context, maxAge time.Duration, maxBytes int64) (int64, error) {
	result, err := s.db.ExecContext(ctx, "DELETE FROM outbox WHERE created_at < ?", time.Now().UTC().Add(-maxAge).Format(time.RFC3339Nano))
	if err != nil {
		return 0, err
	}
	deleted, _ := result.RowsAffected()
	for {
		_, total, err := s.OutboxStats(ctx)
		if err != nil || total <= maxBytes {
			return deleted, err
		}
		result, err := s.db.ExecContext(ctx, "DELETE FROM outbox WHERE id IN (SELECT id FROM outbox ORDER BY id LIMIT 100)")
		if err != nil {
			return deleted, err
		}
		affected, _ := result.RowsAffected()
		if affected == 0 {
			return deleted, nil
		}
		deleted += affected
	}
}

// ── Package state ───────────────────────────────────────────────────────────

// PackageState is the package list the server last accepted.
type PackageState struct {
	Manager  string
	Hash     string
	Packages string
	SentAt   time.Time
}

// PackageState returns the last accepted list, or ErrNotFound.
func (s *Store) PackageState(ctx context.Context) (*PackageState, error) {
	var state PackageState
	var sentAt sql.NullString
	err := s.db.QueryRowContext(ctx, "SELECT manager, hash, packages, sent_at FROM package_state WHERE id = 1").Scan(&state.Manager, &state.Hash, &state.Packages, &sentAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	state.SentAt = parseTime(sentAt)
	return &state, nil
}

// SavePackageState stores the list the server accepted.
func (s *Store) SavePackageState(ctx context.Context, manager, hash, packages string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO package_state (id, manager, hash, packages, sent_at) VALUES (1, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET manager = excluded.manager, hash = excluded.hash, packages = excluded.packages, sent_at = excluded.sent_at`,
		manager, hash, packages, now())
	return err
}

// ── Audit log ──────────────────────────────────────────────────────────

// AuditEntry is a change made through the local UI or the CLI.
type AuditEntry struct {
	At     time.Time
	Actor  string
	Action string
	Detail string
}

// Audit appends an entry; the newest 1000 entries are kept.
func (s *Store) Audit(ctx context.Context, actor, action, detail string) error {
	if _, err := s.db.ExecContext(ctx, "INSERT INTO audit_log (at, actor, action, detail) VALUES (?, ?, ?, ?)", now(), actor, action, detail); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM audit_log WHERE id NOT IN (SELECT id FROM audit_log ORDER BY id DESC LIMIT 1000)")
	return err
}

// AuditLog returns entries from newest to oldest.
func (s *Store) AuditLog(ctx context.Context, limit int) ([]AuditEntry, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT at, actor, action, detail FROM audit_log ORDER BY id DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []AuditEntry{}
	for rows.Next() {
		var entry AuditEntry
		var at sql.NullString
		if err := rows.Scan(&at, &entry.Actor, &entry.Action, &entry.Detail); err != nil {
			return nil, err
		}
		entry.At = parseTime(at)
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}
