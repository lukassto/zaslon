package uidata

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/uiapi"
)

const sessionSelect = `SELECT session, min(ts), max(ts), count(*), coalesce(sum(verdict = 'allow'), 0), coalesce(sum(verdict = 'ask'), 0), coalesce(sum(verdict = 'deny'), 0), max(tainted),
 coalesce(sum(` + outcomeExpr + ` = 'ran'), 0), coalesce(sum(` + outcomeExpr + ` = 'stopped'), 0),
 coalesce(group_concat(DISTINCT CASE WHEN project <> '' THEN project END), ''), coalesce(group_concat(DISTINCT CASE WHEN host <> '' THEN host END), ''),
 coalesce(min(CASE WHEN tainted = 1 THEN ts END), ''), max(seq)
FROM events WHERE event = 'pre' AND session <> ''`

// scanSession reads one row of sessionSelect. The second result is the
// sequence number of the newest entry, which is the cursor of a session list.
func scanSession(scan func(...any) error) (uiapi.SessionRow, int, error) {
	var r uiapi.SessionRow
	var taint, newest int
	var projects, hosts string
	if err := scan(&r.ID, &r.First, &r.Last, &r.Calls, &r.Allow, &r.Ask, &r.Deny, &taint, &r.Ran, &r.Stopped, &projects, &hosts, &r.TaintAt, &newest); err != nil {
		return r, 0, err
	}
	r.Tainted = taint == 1
	r.Projects, r.Hosts, r.SubagentTypes = splitList(projects), splitList(hosts), []string{}
	return r, newest, nil
}

func splitList(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, ",")
}

// sessionsIn is the condition that keeps the sessions with a call in one of
// the projects (a comma separated list), or all of them for none. The
// condition selects sessions, not calls, so a row still counts the whole
// session, including what it did in other projects.
func sessionsIn(project string) (string, []any) {
	if project == "" {
		return "", nil
	}
	vals := projectValues(project)
	marks := strings.TrimSuffix(strings.Repeat("?,", len(vals)), ",")
	args := make([]any, len(vals))
	for i, v := range vals {
		args[i] = v
	}
	return ` AND session IN (SELECT session FROM events WHERE event = 'pre' AND project IN (` + marks + `))`, args
}

// Sessions returns sessions, most recently active first, of one project or,
// for an empty project, of all. The cursor is the sequence number of the
// newest entry of the last session on the page, so sessions that become active
// meanwhile never shift or repeat a later page. Total counts all matching
// sessions, not the page.
func (s *Store) Sessions(ctx context.Context, project string, before, limit int) (uiapi.SessionList, error) {
	limit = s.limit(limit)
	out := uiapi.SessionList{Items: []uiapi.SessionRow{}}
	in, inArgs := sessionsIn(project)
	if err := s.db.QueryRowContext(ctx, `SELECT count(DISTINCT session) FROM events WHERE event = 'pre' AND session <> ''`+in, inArgs...).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("uidata: sessions total: %w", err)
	}
	having, args := "", inArgs
	if before > 0 {
		having, args = " HAVING max(seq) < ?", append(args, before)
	}
	rows, err := s.db.QueryContext(ctx, sessionSelect+in+` GROUP BY session`+having+` ORDER BY max(seq) DESC LIMIT ?`, append(args, limit+1)...)
	if err != nil {
		return out, fmt.Errorf("uidata: sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	last := 0
	for rows.Next() {
		r, newest, err := scanSession(rows.Scan)
		if err != nil {
			return out, err
		}
		if len(out.Items) == limit {
			out.NextCursor = EncodeCursor(last)
			break
		}
		out.Items = append(out.Items, r)
		last = newest
	}
	return out, wrap(rows.Err())
}

// SessionRow returns the summary of one session.
func (s *Store) SessionRow(ctx context.Context, id string) (uiapi.SessionRow, error) {
	row, _, err := scanSession(s.db.QueryRowContext(ctx, sessionSelect+` AND session = ? GROUP BY session`, id).Scan)
	if err != nil {
		return row, ErrNotFound
	}
	return row, nil
}

// PageLimit is the page length for a requested limit: the configured default
// for none, at most the configured maximum.
func (s *Store) PageLimit(n int) int { return s.limit(n) }

// Session returns one session with its lanes and its newest events.
func (s *Store) Session(ctx context.Context, id string) (uiapi.SessionDetail, error) {
	out := uiapi.SessionDetail{Lanes: []uiapi.Lane{}, Events: []uiapi.Event{}}
	row, _, err := scanSession(s.db.QueryRowContext(ctx, sessionSelect+` AND session = ? GROUP BY session`, id).Scan)
	if err != nil {
		return out, ErrNotFound
	}
	out.Session = row
	lanes, err := s.db.QueryContext(ctx, `SELECT tool, count(*), coalesce(sum(verdict = 'deny'), 0), coalesce(sum(verdict = 'ask'), 0) FROM events WHERE event = 'pre' AND session = ? GROUP BY tool ORDER BY count(*) DESC`, id)
	if err != nil {
		return out, fmt.Errorf("uidata: lanes: %w", err)
	}
	defer func() { _ = lanes.Close() }()
	for lanes.Next() {
		var l uiapi.Lane
		if err := lanes.Scan(&l.Tool, &l.Count, &l.Deny, &l.Ask); err != nil {
			return out, wrap(err)
		}
		out.Lanes = append(out.Lanes, l)
	}
	evs, err := s.Activity(ctx, Filter{Session: id}, s.cfg.Paging.SessionEvents)
	if err != nil {
		return out, err
	}
	out.Events, out.Truncated = evs.Items, evs.NextCursor != ""
	return out, wrap(lanes.Err())
}

// EvidenceDays counts the calls of one shape in one project per UTC day.
func (s *Store) EvidenceDays(ctx context.Context, project, shape string) ([]uiapi.DayCount, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT day, count(*) FROM events WHERE event = 'pre' AND shape = ? AND project = ? GROUP BY day ORDER BY day`, shape, ProjectOf(project))
	if err != nil {
		return nil, fmt.Errorf("uidata: evidence days: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []uiapi.DayCount{}
	for rows.Next() {
		var d uiapi.DayCount
		if err := rows.Scan(&d.Day, &d.Count); err != nil {
			return nil, wrap(err)
		}
		out = append(out, d)
	}
	return out, wrap(rows.Err())
}

// RunsAfter counts the calls of one shape in one project that a learned
// approval lowered since the entry with the sequence number seq.
func (s *Store) RunsAfter(ctx context.Context, project, shape string, seq int) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM events WHERE event = 'pre' AND shape = ? AND project = ? AND approval <> '' AND seq > ?`, shape, ProjectOf(project), seq).Scan(&n)
	return n, wrap(err)
}

// SessionTainted counts the sessions with a tainted call since a time.
func (s *Store) SessionTainted(ctx context.Context, sinceMs int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(DISTINCT session) FROM events WHERE event = 'pre' AND tainted = 1 AND session <> '' AND t_ms >= ?`, sinceMs).Scan(&n)
	return n, wrap(err)
}

// RuleDays counts the calls a rule decided per UTC day.
func (s *Store) RuleDays(ctx context.Context, rule string) ([]uiapi.DayCount, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT day, count(*) FROM events WHERE event = 'pre' AND rule = ? GROUP BY day ORDER BY day`, rule)
	if err != nil {
		return nil, fmt.Errorf("uidata: rule days: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []uiapi.DayCount{}
	for rows.Next() {
		var d uiapi.DayCount
		if err := rows.Scan(&d.Day, &d.Count); err != nil {
			return nil, wrap(err)
		}
		out = append(out, d)
	}
	return out, wrap(rows.Err())
}

// AsksSince returns the asks since a time in milliseconds, newest first, and
// how many there are, for a release preview.
func (s *Store) AsksSince(ctx context.Context, sinceMs int64, limit int) ([]uiapi.Event, int, error) {
	f := Filter{Verdict: "ask", Since: time.UnixMilli(sinceMs)}
	l, err := s.Activity(ctx, f, limit)
	return l.Items, l.Total, err
}

// TaintedSession is a session with a tainted call.
type TaintedSession struct {
	ID      string
	Project string
	Calls   int
	// FirstTaintMs is the time of the first tainted call, LastMs of the last call.
	FirstTaintMs, LastMs int64
}

// TaintedSessions lists the sessions with a tainted call since a time, the
// most recently active first.
func (s *Store) TaintedSessions(ctx context.Context, sinceMs int64, limit int) ([]TaintedSession, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT session, coalesce(max(CASE WHEN project <> '' THEN project END), ''), count(*), min(CASE WHEN tainted = 1 THEN t_ms END), max(t_ms)
FROM events WHERE event = 'pre' AND session <> '' AND session IN (SELECT session FROM events WHERE event = 'pre' AND tainted = 1 AND t_ms >= ?)
GROUP BY session ORDER BY max(seq) DESC LIMIT ?`, sinceMs, limit)
	if err != nil {
		return nil, fmt.Errorf("uidata: tainted sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []TaintedSession
	for rows.Next() {
		var t TaintedSession
		if err := rows.Scan(&t.ID, &t.Project, &t.Calls, &t.FirstTaintMs, &t.LastMs); err != nil {
			return nil, wrap(err)
		}
		out = append(out, t)
	}
	return out, wrap(rows.Err())
}

// RuleCounts counts the calls each rule decided since a time.
func (s *Store) RuleCounts(ctx context.Context, sinceMs int64) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT rule, count(*) FROM events WHERE event = 'pre' AND rule <> '' AND t_ms >= ? GROUP BY rule`, sinceMs)
	if err != nil {
		return nil, fmt.Errorf("uidata: rule counts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]int{}
	for rows.Next() {
		var rule string
		var n int
		if err := rows.Scan(&rule, &n); err != nil {
			return nil, wrap(err)
		}
		out[rule] = n
	}
	return out, wrap(rows.Err())
}
