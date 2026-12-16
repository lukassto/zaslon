package uidata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"sync"
	"time"

	_ "modernc.org/sqlite" // pure Go driver, registers "sqlite"

	"github.com/lukassto/zaslon/internal/audit"
)

// formatVersion is the layout of the index. A file with another value is
// deleted and built again: the index is a cache, never a record. Version 2
// stores the cleaned project and adds the projects view.
const formatVersion = "2"

// Meta keys.
const (
	metaFormat   = "format"
	metaOffset   = "offset"
	metaLastHash = "last_hash"
	metaEntries  = "entries"
	metaChainOK  = "chain_ok"
	metaBuiltAt  = "built_at"
	metaLastTime = "last_time"
)

// Status says how far the index follows the audit log.
type Status struct {
	// State is ready, building, stale or error.
	State string
	// Entries is the number of indexed entries.
	Entries int
	// IndexedUntil is the time of the last indexed entry, empty for none.
	IndexedUntil string
	// ChainOK is nil before the first scan, then the result of the last one.
	ChainOK *bool
	Message string
}

// Store is the index of one audit log.
type Store struct {
	cfg       Config
	auditPath string
	path      string
	now       func() time.Time

	mu     sync.Mutex // serialises refresh and rebuild
	db     *sql.DB
	ro     *sql.DB
	status Status
}

// Open opens or creates the index file at path for the audit log at auditPath.
// A file that is damaged, or has another format, is removed and built again.
func Open(ctx context.Context, cfg Config, path, auditPath string, now func() time.Time) (*Store, error) {
	s := &Store{cfg: cfg, auditPath: auditPath, path: path, now: now, status: Status{State: "building"}}
	if err := s.openDB(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) openDB(ctx context.Context) error {
	for attempt := 0; ; attempt++ {
		err := s.tryOpen(ctx)
		if err == nil {
			return nil
		}
		if attempt > 0 {
			return err
		}
		_ = s.closeAll()
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if rerr := os.Remove(s.path + suffix); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
				return fmt.Errorf("uidata: remove damaged index: %w", rerr)
			}
		}
	}
}

func (s *Store) tryOpen(ctx context.Context) error {
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_RDWR, s.cfg.Index.FileMode)
	if err != nil {
		return fmt.Errorf("uidata: create index: %w", err)
	}
	_ = f.Close()
	dsn := "file:" + (&url.URL{Path: s.path}).EscapedPath() + "?_pragma=busy_timeout(" + strconv.Itoa(s.cfg.Index.BusyTimeoutMs) + ")&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("uidata: open index: %w", err)
	}
	s.db = db
	if _, err := db.ExecContext(ctx, schemaSQL); err != nil {
		return fmt.Errorf("uidata: create schema: %w", err)
	}
	format, _ := s.meta(ctx, metaFormat)
	if format != "" && format != formatVersion {
		return fmt.Errorf("uidata: index format %q is not %q", format, formatVersion)
	}
	return s.setMeta(ctx, s.db, metaFormat, formatVersion)
}

// Close releases both connections.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closeAll()
}

func (s *Store) closeAll() error {
	var errs []error
	for _, db := range []*sql.DB{s.ro, s.db} {
		if db != nil {
			errs = append(errs, db.Close())
		}
	}
	s.ro, s.db = nil, nil
	return errors.Join(errs...)
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func (s *Store) setMeta(ctx context.Context, x execer, key, value string) error {
	_, err := x.ExecContext(ctx, `INSERT INTO meta(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	if err != nil {
		return fmt.Errorf("uidata: write meta %s: %w", key, err)
	}
	return nil
}

func (s *Store) meta(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, wrap(err)
}

// Status returns the last known state of the index.
func (s *Store) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// Position is where the index stands in the audit log.
func (s *Store) position(ctx context.Context) (audit.Resume, int) {
	off, _ := s.meta(ctx, metaOffset)
	last, _ := s.meta(ctx, metaLastHash)
	n, _ := s.meta(ctx, metaEntries)
	o, _ := strconv.ParseInt(off, 10, 64)
	count, _ := strconv.Atoi(n)
	return audit.Resume{Offset: o, LastHash: last}, count
}
