package uidata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
)

// Refresh brings the index up to the end of the audit log. It continues from
// the saved position and starts over when the log no longer continues it
// (rotation, truncation, rewrite). It returns the new entries so a caller can
// feed a live view.
func (s *Store) Refresh(ctx context.Context) ([]audit.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pos, count := s.position(ctx)
	var fresh []audit.Entry
	if pos.LastHash == "" {
		return s.finish(ctx, s.rebuild(ctx, &fresh), &fresh)
	}
	_, err := s.appendFrom(ctx, pos, count, &fresh)
	switch {
	case err == nil:
		return s.finish(ctx, nil, &fresh)
	case errors.Is(err, fs.ErrNotExist):
		return s.finish(ctx, s.rebuild(ctx, &fresh), &fresh)
	}
	fresh = nil // the saved position is gone: everything is new again
	return s.finish(ctx, s.rebuild(ctx, &fresh), &fresh)
}

func (s *Store) finish(ctx context.Context, err error, fresh *[]audit.Entry) ([]audit.Entry, error) {
	n, _ := s.meta(ctx, metaEntries)
	last, _ := s.meta(ctx, metaLastTime)
	count, _ := strconv.Atoi(n)
	st := Status{State: "ready", Entries: count, IndexedUntil: last}
	if err != nil {
		ok := false
		st.State, st.ChainOK, st.Message = "error", &ok, err.Error()
		if errors.Is(err, fs.ErrNotExist) {
			st.State, st.ChainOK, st.Message = "stale", nil, "no audit log yet"
		}
		s.status = st
		return nil, err
	}
	ok := true
	st.ChainOK = &ok
	s.status = st
	return *fresh, nil
}

func (s *Store) appendFrom(ctx context.Context, pos audit.Resume, count int, fresh *[]audit.Entry) (audit.Resume, error) {
	var batch []audit.Entry
	next, err := audit.ScanFrom(s.auditPath, pos, func(e audit.Entry) { batch = append(batch, e) })
	if err != nil {
		return pos, err
	}
	if len(batch) == 0 {
		return next, nil
	}
	if err := s.insert(ctx, batch, count, next); err != nil {
		return pos, err
	}
	*fresh = append(*fresh, batch...)
	return next, nil
}

// rebuild drops every row and reads the whole chain, rotated files first.
func (s *Store) rebuild(ctx context.Context, fresh *[]audit.Entry) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM events; INSERT INTO events_fts(events_fts) VALUES('delete-all'); DELETE FROM meta WHERE key <> ?`, metaFormat); err != nil {
		return fmt.Errorf("uidata: clear index: %w", err)
	}
	var all []audit.Entry
	pos, err := audit.ScanChainFrom(s.auditPath, func(e audit.Entry) { all = append(all, e) })
	if err != nil {
		return err
	}
	if len(all) > 0 {
		if err := s.insert(ctx, all, 0, pos); err != nil {
			return err
		}
	}
	*fresh = all
	return s.setMeta(ctx, s.db, metaBuiltAt, s.now().UTC().Format(time.RFC3339))
}

// insert writes entries numbered after count, in batches, and saves the new
// position in the same transaction as the last batch, so the index and its
// position never disagree.
func (s *Store) insert(ctx context.Context, entries []audit.Entry, count int, pos audit.Resume) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("uidata: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	ev, err := tx.PrepareContext(ctx, insertEvent)
	if err != nil {
		return fmt.Errorf("uidata: prepare: %w", err)
	}
	defer func() { _ = ev.Close() }()
	fts, err := tx.PrepareContext(ctx, `INSERT INTO events_fts(rowid, preview, shape, rule, tool, project) VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("uidata: prepare: %w", err)
	}
	defer func() { _ = fts.Close() }()
	for i, e := range entries {
		seq := count + i + 1
		if err := writeEvent(ctx, ev, fts, seq, e); err != nil {
			return err
		}
	}
	last := entries[len(entries)-1]
	for k, v := range map[string]string{
		metaOffset: strconv.FormatInt(pos.Offset, 10), metaLastHash: pos.LastHash,
		metaEntries: strconv.Itoa(count + len(entries)), metaChainOK: "1", metaLastTime: last.Time,
	} {
		if err := s.setMeta(ctx, tx, k, v); err != nil {
			return err
		}
	}
	return wrap(tx.Commit())
}

const insertEvent = `INSERT INTO events(seq, ts, t_ms, day, session, event, tool, verdict, rule, monitored, reason, input_sha256, preview, shape, host, project, tainted, approval, confirmed_by, tool_use, hash)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

func writeEvent(ctx context.Context, ev, fts *sql.Stmt, seq int, e audit.Entry) error {
	t, _ := time.Parse(time.RFC3339Nano, e.Time)
	day := e.Time
	if len(day) >= 10 {
		day = day[:10]
	}
	project := ProjectOf(e.Project)
	_, err := ev.ExecContext(ctx, seq, e.Time, t.UnixMilli(), day, e.Session, e.Event, e.Tool, e.Verdict, e.Rule, b2i(e.Monitored), e.Reason,
		e.InputSHA256, e.Preview, e.Shape, e.Host, project, b2i(e.Tainted), e.Approval, e.ConfirmedBy, e.ToolUse, e.Hash)
	if err != nil {
		return fmt.Errorf("uidata: insert entry: %w", err)
	}
	if _, err := fts.ExecContext(ctx, seq, e.Preview, e.Shape, e.Rule, e.Tool, project); err != nil {
		return fmt.Errorf("uidata: index text: %w", err)
	}
	return nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
