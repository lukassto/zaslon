package uidata

import (
	"context"
	"fmt"
	"strings"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// Group kinds of a search page.
const (
	GroupRule    = "rule"
	GroupSession = "session"
)

// SessionGroupPage is one page of the sessions that have a call matching any
// of a set of words.
type SessionGroupPage struct {
	Groups []uiapi.SearchGroup
	// Next is the cursor of the page after this one, empty on the last page.
	Next string
	// Total counts every matching session, not the page.
	Total int
}

// anyOf is the filter of the calls that match at least one of the words.
// SessionGroups narrows it to a project when it gets one.
func anyOf(terms []string) Filter { return Filter{AnyText: terms} }

// RuleCalls counts the calls that a rule decided and returns the newest ones,
// only those of the project when one is given.
func (s *Store) RuleCalls(ctx context.Context, rule, project string) (int, []uiapi.Event, error) {
	f := Filter{Rule: rule, Project: project}
	cond, args := f.where(s.cfg, "")
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM events WHERE `+cond, args...).Scan(&n); err != nil {
		return 0, nil, fmt.Errorf("uidata: rule calls: %w", err)
	}
	items, err := s.newest(ctx, f, s.cfg.Search.RuleExamples)
	return n, items, err
}

// SessionGroups pages through the sessions with a call that matches any of the
// words, the one with the newest matching call first. The cursor is the
// sequence number of that call in the last session on the page, so it stays put
// while new calls arrive, like the cursor of the activity list. Each group
// carries the count of its matching calls and the newest few.
func (s *Store) SessionGroups(ctx context.Context, terms []string, project string, before, limit int) (SessionGroupPage, error) {
	var out SessionGroupPage
	limit = s.limit(limit)
	f := anyOf(terms)
	f.Project = project
	cond, args := f.where(s.cfg, "")
	cond += " AND session <> ''"
	if err := s.db.QueryRowContext(ctx, `SELECT count(DISTINCT session) FROM events WHERE `+cond, args...).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("uidata: session groups: %w", err)
	}
	having, hargs := "", args
	if before > 0 {
		having, hargs = " HAVING max(seq) < ?", append(append([]any{}, args...), before)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT session, count(*), max(seq) FROM events WHERE `+cond+` GROUP BY session`+having+` ORDER BY max(seq) DESC LIMIT ?`, append(hargs, limit+1)...) //nolint:gosec // G202: cond is built from constants and bound placeholders
	if err != nil {
		return out, fmt.Errorf("uidata: session groups: %w", err)
	}
	defer func() { _ = rows.Close() }()
	last := 0
	for rows.Next() {
		g := uiapi.SearchGroup{Kind: GroupSession, Matched: []uiapi.SearchMatch{}}
		var newest int
		if err := rows.Scan(&g.Key, &g.Count, &newest); err != nil {
			return out, wrap(err)
		}
		if len(out.Groups) == limit {
			out.Next = EncodeCursor(last)
			break
		}
		last = newest
		out.Groups = append(out.Groups, g)
	}
	if err := rows.Err(); err != nil {
		return out, wrap(err)
	}
	for i, g := range out.Groups {
		sf := f
		sf.Session = g.Key
		if out.Groups[i].Items, err = s.newest(ctx, sf, s.cfg.Search.SessionExamples); err != nil {
			return out, err
		}
	}
	return out, nil
}

// newest returns the newest calls that a filter selects.
func (s *Store) newest(ctx context.Context, f Filter, n int) ([]uiapi.Event, error) {
	cond, args := f.where(s.cfg, "")
	rows, err := s.db.QueryContext(ctx, `SELECT `+eventColumns+` FROM events WHERE `+cond+` ORDER BY seq DESC LIMIT ?`, append(args, n)...) //nolint:gosec // G202: constants and bound placeholders
	if err != nil {
		return nil, fmt.Errorf("uidata: newest calls: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := []uiapi.Event{}
	for rows.Next() {
		e, err := eventOf(rows.Scan)
		if err != nil {
			return nil, wrap(err)
		}
		items = append(items, e)
	}
	return items, wrap(rows.Err())
}

// ftsAny turns words into one FTS5 query that matches a call with any of them.
// Every word is a quoted prefix term, like in ftsQuery.
func ftsAny(cfg Config, words []string) string {
	var terms []string
	for _, w := range words {
		if len(terms) >= cfg.Search.MaxTerms {
			break
		}
		if q := ftsQuery(cfg, w); q != "" {
			terms = append(terms, q)
		}
	}
	return strings.Join(terms, " OR ")
}
