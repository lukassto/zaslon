package uidata

import (
	"context"
	"fmt"
	"time"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// NoneKey is the bucket key of calls without a rule or project.
const NoneKey = "(none)"

// Overview summarises the calls of the last days days up to now.
func (s *Store) Overview(ctx context.Context, days int, now time.Time) (uiapi.Overview, error) {
	if days < 1 {
		days = s.cfg.Overview.DefaultDays
	}
	days = min(days, s.cfg.Overview.MaxDays)
	until := now.UTC()
	since := until.Add(-time.Duration(days) * 24 * time.Hour)
	prev := since.Add(-time.Duration(days) * 24 * time.Hour)
	out := uiapi.Overview{Since: since.Format(time.RFC3339), Until: until.Format(time.RFC3339), Days: days, Series: []uiapi.Day{}}
	var err error
	if out.Totals, err = s.totals(ctx, since, until); err != nil {
		return out, err
	}
	if out.Previous, err = s.totals(ctx, prev, since); err != nil {
		return out, err
	}
	if out.Series, err = s.series(ctx, since, until); err != nil {
		return out, err
	}
	if out.Breakdowns, err = s.breakdowns(ctx, since, until); err != nil {
		return out, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT count(DISTINCT session), count(DISTINCT CASE WHEN tainted = 1 THEN session END) FROM events WHERE event = 'pre' AND session <> '' AND t_ms >= ? AND t_ms < ?`,
		since.UnixMilli(), until.UnixMilli()).Scan(&out.Sessions, &out.TaintedSessions)
	return out, wrap(err)
}

func (s *Store) totals(ctx context.Context, from, to time.Time) (uiapi.Totals, error) {
	var t uiapi.Totals
	err := s.db.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(verdict = 'allow'), 0), coalesce(sum(verdict = 'ask'), 0), coalesce(sum(verdict = 'deny'), 0), coalesce(sum(monitored), 0)
FROM events WHERE event = 'pre' AND t_ms >= ? AND t_ms < ?`, from.UnixMilli(), to.UnixMilli()).Scan(&t.Calls, &t.Allow, &t.Ask, &t.Deny, &t.Monitored)
	if err != nil {
		return t, fmt.Errorf("uidata: totals: %w", err)
	}
	if t.Calls > 0 {
		t.AskRate = float64(t.Ask) / float64(t.Calls)
	}
	return t, nil
}

// series returns one point per UTC day of the period, empty days included.
func (s *Store) series(ctx context.Context, from, to time.Time) ([]uiapi.Day, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT day, coalesce(sum(verdict = 'allow'), 0), coalesce(sum(verdict = 'ask'), 0), coalesce(sum(verdict = 'deny'), 0)
FROM events WHERE event = 'pre' AND t_ms >= ? AND t_ms < ? GROUP BY day`, from.UnixMilli(), to.UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("uidata: series: %w", err)
	}
	defer func() { _ = rows.Close() }()
	byDay := map[string]uiapi.Day{}
	for rows.Next() {
		var d uiapi.Day
		if err := rows.Scan(&d.Day, &d.Allow, &d.Ask, &d.Deny); err != nil {
			return nil, wrap(err)
		}
		byDay[d.Day] = d
	}
	if err := rows.Err(); err != nil {
		return nil, wrap(err)
	}
	out := []uiapi.Day{}
	for t := from.Truncate(24 * time.Hour); t.Before(to); t = t.Add(24 * time.Hour) {
		key := t.Format(time.DateOnly)
		d, ok := byDay[key]
		if !ok {
			d = uiapi.Day{Day: key}
		}
		out = append(out, d)
	}
	return out, nil
}

func (s *Store) breakdowns(ctx context.Context, from, to time.Time) (uiapi.Breakdowns, error) {
	var b uiapi.Breakdowns
	var err error
	for _, t := range []struct {
		dim  string
		dest *uiapi.Breakdown
	}{{"rule", &b.Rules}, {"tool", &b.Tools}, {"project", &b.Projects}, {"verdict", &b.Verdicts}, {"decided_by", &b.DecidedBy}} {
		if *t.dest, err = s.breakdown(ctx, t.dim, from, to); err != nil {
			return b, err
		}
	}
	return b, nil
}

// breakdown counts calls per value of one dimension, a column or the derived
// decided_by: the top values, then one Other bucket with the rest.
func (s *Store) breakdown(ctx context.Context, col string, from, to time.Time) (uiapi.Breakdown, error) {
	out := uiapi.Breakdown{Dimension: col, Buckets: []uiapi.Bucket{}}
	x := exprOf(col)
	rows, err := s.db.QueryContext(ctx, `SELECT `+x+`, count(*) FROM events WHERE event = 'pre' AND t_ms >= ? AND t_ms < ? GROUP BY 1 ORDER BY count(*) DESC, 1`, //nolint:gosec // G202: x is a fixed column name or a constant expression
		from.UnixMilli(), to.UnixMilli())
	if err != nil {
		return out, fmt.Errorf("uidata: breakdown %s: %w", col, err)
	}
	defer func() { _ = rows.Close() }()
	var all []uiapi.Bucket
	for rows.Next() {
		var b uiapi.Bucket
		if err := rows.Scan(&b.Key, &b.Count); err != nil {
			return out, wrap(err)
		}
		if b.Key == "" {
			b.Key = NoneKey
		}
		out.Total += b.Count
		all = append(all, b)
	}
	if err := rows.Err(); err != nil {
		return out, wrap(err)
	}
	out.Buckets = TopWithOther(all, s.cfg.Overview.TopN, out.Total)
	return out, nil
}

// TopWithOther keeps the first n buckets and rolls the rest into one Other
// bucket. Shares are of total.
func TopWithOther(all []uiapi.Bucket, n, total int) []uiapi.Bucket {
	out := []uiapi.Bucket{}
	rest := 0
	for i, b := range all {
		if i < n {
			out = append(out, b)
			continue
		}
		rest += b.Count
	}
	if rest > 0 {
		out = append(out, uiapi.Bucket{Key: "Other", Count: rest, Other: true})
	}
	for i := range out {
		if total > 0 {
			out[i].Share = float64(out[i].Count) / float64(total)
		}
	}
	return out
}
