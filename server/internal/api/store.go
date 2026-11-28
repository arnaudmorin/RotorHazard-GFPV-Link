package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
	_ "modernc.org/sqlite" // pure Go SQLite driver, no cgo
)

//go:embed migrations/*.sql
var migrations embed.FS

// Statuses an event can have. Only live events accept pushes; archived ones are not listed.
var Statuses = []string{"live", "locked", "archived"}

// Store wraps the SQLite database.
type Store struct {
	db *sql.DB
}

// Open opens (and creates) the SQLite database at path, or an in-memory one for ":memory:",
// and applies pending migrations.
func Open(path string) (*Store, error) {
	pragmas := "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"
	var dsn string
	if path == ":memory:" {
		dsn = "file::memory:?" + pragmas
	} else {
		dsn = "file:" + path + "?" + pragmas + "&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if path == ":memory:" {
		db.SetMaxOpenConns(1) // every connection would get its own empty database
	} else {
		db.SetMaxOpenConns(8)
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

// DB exposes the handle (tests).
func (s *Store) DB() *sql.DB { return s.db }

// migrate applies migrations/*.sql in name order, tracked in schema_migrations.
func (s *Store) migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (name TEXT NOT NULL PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		return err
	}
	done := map[string]bool{}
	rows, err := s.db.Query(`SELECT name FROM schema_migrations`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return err
		}
		done[n] = true
	}
	rows.Close()

	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)
	for _, name := range names {
		base := strings.TrimPrefix(name, "migrations/")
		if done[base] {
			continue
		}
		raw, err := migrations.ReadFile(name)
		if err != nil {
			return err
		}
		err = s.tx(func(tx *sql.Tx) error {
			if _, err := tx.Exec(string(raw)); err != nil {
				return fmt.Errorf("%s: %w", base, err)
			}
			_, err := tx.Exec(`INSERT INTO schema_migrations (name, applied_at) VALUES (?, ?)`, base, now())
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) tx(fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

func now() string { return time.Now().UTC().Format("2006-01-02 15:04:05") }

// Event is one row of the events table.
type Event struct {
	ID            int64
	Slug          string
	Name          string
	Date          *string
	TokenHash     string
	Status        string
	CurrentHeatID *int64
	LiveState     string
	LiveUpdatedAt *int64
	Revision      int64
	PluginVersion *string
	CreatedAt     string
	UpdatedAt     string
}

// FindBySlug returns the event, or nil when there is none.
func (s *Store) FindBySlug(slug string) (*Event, error) {
	var e Event
	err := s.db.QueryRow(`SELECT id, slug, name, event_date, push_token_hash, status, current_heat_id, live_state,
		live_updated_at, revision, plugin_version, created_at, updated_at FROM events WHERE slug = ?`, slug).
		Scan(&e.ID, &e.Slug, &e.Name, &e.Date, &e.TokenHash, &e.Status, &e.CurrentHeatID, &e.LiveState,
			&e.LiveUpdatedAt, &e.Revision, &e.PluginVersion, &e.CreatedAt, &e.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// PublicListItem is one entry of GET /api/v2/events.
type PublicListItem struct {
	Slug      string  `json:"slug"`
	Name      string  `json:"name"`
	Date      *string `json:"date"`
	Status    string  `json:"status"`
	UpdatedAt string  `json:"updated_at"`
}

// ListVisible: not archived, live first, then most recently updated.
func (s *Store) ListVisible() ([]PublicListItem, error) {
	rows, err := s.db.Query(`SELECT slug, name, event_date, status, updated_at FROM events
		WHERE status <> 'archived'
		ORDER BY CASE status WHEN 'live' THEN 0 ELSE 1 END, updated_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PublicListItem{}
	for rows.Next() {
		var it PublicListItem
		if err := rows.Scan(&it.Slug, &it.Name, &it.Date, &it.Status, &it.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// AdminListItem is one entry of GET /api/v2/admin/events.
type AdminListItem struct {
	Slug          string  `json:"slug"`
	Name          string  `json:"name"`
	Date          *string `json:"date"`
	Status        string  `json:"status"`
	Revision      int64   `json:"revision"`
	PluginVersion *string `json:"plugin_version"`
	LiveState     string  `json:"live_state"`
	CreatedAt     string  `json:"created_at"`
	UpdatedAt     string  `json:"updated_at"`
	Counts        struct {
		Pilots int64 `json:"pilots"`
		Heats  int64 `json:"heats"`
		Races  int64 `json:"races"`
	} `json:"counts"`
}

// ListAll: every event, newest first, with what the timer has pushed.
func (s *Store) ListAll() ([]AdminListItem, error) {
	rows, err := s.db.Query(`SELECT e.slug, e.name, e.event_date, e.status, e.revision, e.plugin_version, e.live_state,
			e.created_at, e.updated_at,
			(SELECT COUNT(*) FROM pilots p WHERE p.event_id = e.id),
			(SELECT COUNT(*) FROM heats h WHERE h.event_id = e.id),
			(SELECT COUNT(*) FROM races r WHERE r.event_id = e.id)
		FROM events e ORDER BY e.created_at DESC, e.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminListItem{}
	for rows.Next() {
		var it AdminListItem
		if err := rows.Scan(&it.Slug, &it.Name, &it.Date, &it.Status, &it.Revision, &it.PluginVersion, &it.LiveState,
			&it.CreatedAt, &it.UpdatedAt, &it.Counts.Pilots, &it.Counts.Heats, &it.Counts.Races); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Created is returned once, when an event is created: the push token is not stored in clear.
type Created struct {
	Slug  string `json:"slug"`
	Token string `json:"token"`
}

// Create adds a live event and returns its slug and push token.
func (s *Store) Create(name string, date *string) (Created, error) {
	token := makeToken()
	ts := now()
	for attempt := 0; ; attempt++ {
		slug := makeSlug(name)
		_, err := s.db.Exec(`INSERT INTO events (slug, name, event_date, push_token_hash, status, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'live', ?, ?)`, slug, name, date, hashToken(token), ts, ts)
		if err == nil {
			return Created{Slug: slug, Token: token}, nil
		}
		if attempt >= 5 || !strings.Contains(err.Error(), "UNIQUE") {
			return Created{}, err
		}
	}
}

// Update renames or re-dates an event. The revision is bumped: phones must refetch.
func (s *Store) Update(slug, name string, date *string) error {
	_, err := s.db.Exec(`UPDATE events SET name = ?, event_date = ?, revision = revision + 1, updated_at = ? WHERE slug = ?`,
		name, date, now(), slug)
	return err
}

// RotateToken sets a new push token and returns it ("" for an unknown event).
func (s *Store) RotateToken(slug string) (string, error) {
	token := makeToken()
	res, err := s.db.Exec(`UPDATE events SET push_token_hash = ?, updated_at = ? WHERE slug = ?`, hashToken(token), now(), slug)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", nil
	}
	return token, nil
}

// SetStatus changes live/locked/archived. Returns false for an unknown event.
func (s *Store) SetStatus(slug, status string) (bool, error) {
	if !contains(Statuses, status) {
		return false, fmt.Errorf("unknown status %q", status)
	}
	// The status is part of the public event: bump the revision so phones refetch.
	res, err := s.db.Exec(`UPDATE events SET status = ?, revision = revision + 1, updated_at = ? WHERE slug = ?`, status, now(), slug)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// TokenMatches compares in constant time.
func (e *Event) TokenMatches(token string) bool {
	return subtle.ConstantTimeCompare([]byte(e.TokenHash), []byte(hashToken(token))) == 1
}

func makeToken() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// makeSlug: "Coupe de Noël" -> "coupe-de-noel-x7k2".
func makeSlug(name string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(name) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	base := strings.Trim(nonSlug.ReplaceAllString(b.String(), "-"), "-")
	if len(base) > 40 {
		base = base[:40]
	}
	base = strings.Trim(base, "-")
	if base == "" {
		base = "event"
	}
	const alphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	suffix := make([]byte, 4)
	for i := range suffix {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			panic(err)
		}
		suffix[i] = alphabet[n.Int64()]
	}
	return base + "-" + string(suffix)
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
