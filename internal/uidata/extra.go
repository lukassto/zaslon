package uidata

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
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

// ExportMax is the most lines one export holds.
const ExportMax = 10000

// Export writes the filtered events as JSON lines, oldest first. The index
// holds shapes and redacted previews only, so no secret text can be in it.
func (s *Store) Export(ctx context.Context, f Filter, w io.Writer) error {
	f.Before = 0
	cond, args := f.where(s.cfg, "")
	rows, err := s.db.QueryContext(ctx, `SELECT `+eventColumns+` FROM events WHERE `+cond+` ORDER BY seq LIMIT ?`, append(args, ExportMax)...) //nolint:gosec // G202: constants and bound placeholders
	if err != nil {
		return fmt.Errorf("uidata: export: %w", err)
	}
	defer func() { _ = rows.Close() }()
	enc := json.NewEncoder(w)
	for rows.Next() {
		e, err := eventOf(rows.Scan)
		if err != nil {
			return err
		}
		if err := enc.Encode(e); err != nil {
			return wrap(err)
		}
	}
	return wrap(rows.Err())
}

// like turns a word into a LIKE pattern in which %, _ and the escape are plain.
func like(w string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(w) + "%"
}

const searchTop = 8

// Search looks for q in rules, command shapes, reasons and sessions, and groups
// the matching events by rule and by session. Rule summaries are added by the
// caller, which knows the rule list.
func (s *Store) Search(ctx context.Context, q string) (uiapi.SearchResults, error) {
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
	hits, err := s.Activity(ctx, Filter{Text: q}, s.cfg.Paging.MaxLimit)
	if err != nil {
		return out, err
	}
	out.Groups = group(hits.Items)
	return out, nil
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

// group collects events by rule and by session, a few of each, largest first.
func group(items []uiapi.Event) []uiapi.SearchGroup {
	const perGroup, maxGroups = 5, 6
	byRule, bySession := map[string]*uiapi.SearchGroup{}, map[string]*uiapi.SearchGroup{}
	var rules, sessions []*uiapi.SearchGroup
	put := func(m map[string]*uiapi.SearchGroup, list *[]*uiapi.SearchGroup, kind, key string, e uiapi.Event) {
		if key == "" {
			return
		}
		g, ok := m[key]
		if !ok {
			g = &uiapi.SearchGroup{Kind: kind, Key: key, Items: []uiapi.Event{}}
			m[key] = g
			*list = append(*list, g)
		}
		g.Count++
		if len(g.Items) < perGroup {
			g.Items = append(g.Items, e)
		}
	}
	for _, e := range items {
		put(byRule, &rules, "rule", e.Rule, e)
		put(bySession, &sessions, "session", e.Session, e)
	}
	out := []uiapi.SearchGroup{}
	for _, list := range [][]*uiapi.SearchGroup{rules, sessions} {
		for i, g := range list {
			if i >= maxGroups {
				break
			}
			out = append(out, *g)
		}
	}
	return out
}
