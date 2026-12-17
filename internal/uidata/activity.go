package uidata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// Page limits the length of a list: the configured default for 0, the maximum for more.
func (s *Store) limit(n int) int {
	switch {
	case n <= 0:
		return s.cfg.Paging.DefaultLimit
	case n > s.cfg.Paging.MaxLimit:
		return s.cfg.Paging.MaxLimit
	}
	return n
}

// Activity returns one page of events, newest first, with the facets of the
// whole selection and the total.
func (s *Store) Activity(ctx context.Context, f Filter, limit int) (uiapi.ActivityList, error) {
	limit = s.limit(limit)
	out := uiapi.ActivityList{Items: []uiapi.Event{}}
	cond, args := f.where(s.cfg, "")
	rows, err := s.db.QueryContext(ctx, `SELECT `+eventColumns+` FROM events WHERE `+cond+` ORDER BY seq DESC LIMIT ?`, append(args, limit+1)...) //nolint:gosec // G202: eventColumns is a constant and cond is built from bound placeholders
	if err != nil {
		return out, fmt.Errorf("uidata: activity: %w", err)
	}
	defer func() { _ = rows.Close() }()
	last := 0
	for rows.Next() {
		e, err := eventOf(rows.Scan)
		if err != nil {
			return out, fmt.Errorf("uidata: activity row: %w", err)
		}
		if len(out.Items) == limit {
			out.NextCursor = EncodeCursor(last)
			break
		}
		out.Items = append(out.Items, e)
		last, _ = strconv.Atoi(e.ID)
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("uidata: activity: %w", err)
	}
	return s.addFacets(ctx, f, out)
}

func (s *Store) addFacets(ctx context.Context, f Filter, out uiapi.ActivityList) (uiapi.ActivityList, error) {
	f.Before = 0
	cond, args := f.where(s.cfg, "")
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM events WHERE `+cond, args...).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("uidata: total: %w", err)
	}
	var err error
	targets := []struct {
		col  string
		dest *[]uiapi.Count
	}{{"verdict", &out.Facets.Verdict}, {"tool", &out.Facets.Tool}, {"rule", &out.Facets.Rule}, {"project", &out.Facets.Project}, {"event", &out.Facets.Event}, {"decided_by", &out.Facets.DecidedBy}, {"session", &out.Facets.Session}, {"host", &out.Facets.Agent}, {"confirmed_by", &out.Facets.ConfirmedBy}}
	for _, t := range targets {
		// A facet ignores its own filter, so the person sees the other choices.
		if *t.dest, err = s.facet(ctx, f, t.col); err != nil {
			return out, err
		}
	}
	out.Facets.Subagent = []uiapi.Count{}
	out.Series, err = s.hours(ctx, f)
	return out, err
}

func (s *Store) facet(ctx context.Context, f Filter, col string) ([]uiapi.Count, error) {
	cond, args := f.where(s.cfg, col)
	x := exprOf(col)
	rows, err := s.db.QueryContext(ctx, `SELECT `+x+` AS v, count(*) FROM events WHERE `+cond+` AND `+x+` <> '' GROUP BY v ORDER BY count(*) DESC, v LIMIT ?`, append(args, s.cfg.Paging.FacetValues)...) //nolint:gosec // G202: col is one of a few fixed column names
	if err != nil {
		return nil, fmt.Errorf("uidata: facet %s: %w", col, err)
	}
	defer func() { _ = rows.Close() }()
	out := []uiapi.Count{}
	for rows.Next() {
		var c uiapi.Count
		if err := rows.Scan(&c.Value, &c.Count); err != nil {
			return nil, fmt.Errorf("uidata: facet %s: %w", col, err)
		}
		out = append(out, c)
	}
	return out, wrap(rows.Err())
}

// ErrNotFound means no event has the id.
var ErrNotFound = errors.New("uidata: not found")

// Event returns one event by id.
func (s *Store) Event(ctx context.Context, id string) (uiapi.Event, error) {
	n, err := strconv.Atoi(id)
	if err != nil {
		return uiapi.Event{}, ErrNotFound
	}
	e, err := eventOf(s.db.QueryRowContext(ctx, `SELECT `+eventColumns+` FROM events WHERE seq = ?`, n).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return uiapi.Event{}, ErrNotFound
	}
	return e, err
}

// Related returns the entries that share the tool use id of an event, oldest
// first: the pre entry, the post entry and what came between.
func (s *Store) Related(ctx context.Context, toolUse string, limit int) ([]uiapi.Event, error) {
	out := []uiapi.Event{}
	if toolUse == "" {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+eventColumns+` FROM events WHERE tool_use = ? ORDER BY seq LIMIT ?`, toolUse, s.limit(limit))
	if err != nil {
		return out, fmt.Errorf("uidata: related: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		e, err := eventOf(rows.Scan)
		if err != nil {
			return out, err
		}
		out = append(out, e)
	}
	return out, wrap(rows.Err())
}

// After returns events with a sequence number above seq, oldest first, for the
// live feed.
func (s *Store) After(ctx context.Context, seq, limit int) ([]uiapi.Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+eventColumns+` FROM events WHERE seq > ? ORDER BY seq LIMIT ?`, seq, s.limit(limit))
	if err != nil {
		return nil, fmt.Errorf("uidata: after: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []uiapi.Event{}
	for rows.Next() {
		e, err := eventOf(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, wrap(rows.Err())
}

// LastSeq returns the sequence number of the newest entry, 0 for an empty log.
func (s *Store) LastSeq(ctx context.Context) (int, error) {
	var n sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT max(seq) FROM events`).Scan(&n)
	return int(n.Int64), err
}
