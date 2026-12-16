package uidata

import (
	"context"
	"fmt"
	"strings"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// hourBuckets is how many hourly buckets of the filtered range the activity chart gets: the longest range of
// the page, 14 days, so the chart never loses the oldest hours of a long range.
const hourBuckets = 14 * 24

const (
	hoursHead = `SELECT substr(ts, 1, 13) AS h, coalesce(sum(verdict = 'allow'), 0), coalesce(sum(verdict = 'ask'), 0), coalesce(sum(verdict = 'deny'), 0) FROM events WHERE `
	hoursTail = ` GROUP BY h ORDER BY h DESC LIMIT ?`
)

// hours returns the verdicts per hour of the filtered range, oldest first. The
// page cursor does not narrow the chart.
func (s *Store) hours(ctx context.Context, f Filter) ([]uiapi.Hour, error) {
	f.Before = 0
	cond, args := f.where(s.cfg, "")
	query := hoursHead + cond + hoursTail //nolint:gosec // G202: cond is built from bound placeholders
	rows, err := s.db.QueryContext(ctx, query, append(args, hourBuckets)...)
	if err != nil {
		return nil, fmt.Errorf("uidata: hours: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var desc []uiapi.Hour
	for rows.Next() {
		var h uiapi.Hour
		if err := rows.Scan(&h.Time, &h.Allow, &h.Ask, &h.Deny); err != nil {
			return nil, wrap(err)
		}
		h.Time += ":00:00Z"
		desc = append(desc, h)
	}
	out := make([]uiapi.Hour, 0, len(desc))
	for i := len(desc) - 1; i >= 0; i-- {
		out = append(out, desc[i])
	}
	return out, wrap(rows.Err())
}

// like turns a word into a LIKE pattern in which %, _ and the escape are plain.
func like(w string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(w) + "%"
}

const searchTop = 8

// Search looks for q in rules, command shapes, reasons and sessions, and groups
// the matching events by rule or by session, one page of groups at a time (see
// searchGroups). Rule summaries are added by the caller, which knows the rule
// list.
func (s *Store) Search(ctx context.Context, q string, page SearchPage) (uiapi.SearchResults, error) {
	out := uiapi.SearchResults{Query: q, Rules: []uiapi.SearchRule{}, Shapes: []uiapi.SearchShape{}, Reasons: []uiapi.SearchReason{}, Sessions: []uiapi.SearchSession{}, Groups: []uiapi.SearchGroup{}}
	q = strings.TrimSpace(q)
	if q == "" {
		return out, nil
	}
	p := like(q)
	if err := s.scanRows(ctx, `SELECT rule, verdict, count(*) FROM events WHERE event = 'pre' AND rule LIKE ? ESCAPE '\' GROUP BY rule, verdict ORDER BY count(*) DESC LIMIT ?`, []any{p, searchTop},
		func(sc func(...any) error) error {
			var r uiapi.SearchRule
			err := sc(&r.ID, &r.Verdict, &r.Hits)
			out.Rules = append(out.Rules, r)
			return err
		}); err != nil {
		return out, err
	}
	if err := s.scanRows(ctx, `SELECT shape, project, count(*) FROM events WHERE event = 'pre' AND shape LIKE ? ESCAPE '\' GROUP BY shape, project ORDER BY count(*) DESC LIMIT ?`, []any{p, searchTop},
		func(sc func(...any) error) error {
			var r uiapi.SearchShape
			err := sc(&r.Shape, &r.Project, &r.Count)
			out.Shapes = append(out.Shapes, r)
			return err
		}); err != nil {
		return out, err
	}
	if err := s.scanRows(ctx, `SELECT reason, count(*) FROM events WHERE event = 'pre' AND reason <> '' AND reason LIKE ? ESCAPE '\' GROUP BY reason ORDER BY count(*) DESC LIMIT ?`, []any{p, searchTop},
		func(sc func(...any) error) error {
			var r uiapi.SearchReason
			err := sc(&r.Reason, &r.Count)
			out.Reasons = append(out.Reasons, r)
			return err
		}); err != nil {
		return out, err
	}
	if err := s.scanRows(ctx, `SELECT session, max(ts), count(*) FROM events WHERE event = 'pre' AND session LIKE ? ESCAPE '\' GROUP BY session ORDER BY max(seq) DESC LIMIT ?`, []any{p, searchTop},
		func(sc func(...any) error) error {
			var r uiapi.SearchSession
			err := sc(&r.ID, &r.Last, &r.Calls)
			out.Sessions = append(out.Sessions, r)
			return err
		}); err != nil {
		return out, err
	}
	return s.searchGroups(ctx, out, q, page)
}

func (s *Store) scanRows(ctx context.Context, query string, args []any, each func(func(...any) error) error) error {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("uidata: search: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := each(rows.Scan); err != nil {
			return err
		}
	}
	return wrap(rows.Err())
}
