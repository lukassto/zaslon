package uidata

import (
	"context"
	"fmt"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// Group kinds of a search page.
const (
	GroupRule    = "rule"
	GroupSession = "session"
)

// SearchPage selects which groups of a search come back. Group is GroupRule or
// GroupSession, empty means GroupRule. Before is the cursor: only groups whose
// newest event has a smaller sequence number. Limit follows the paging limits.
type SearchPage struct {
	Group  string
	Before int
	Limit  int
}

// groupColumn maps a group kind to the column it groups by. The column is
// part of the statement, so only these two values may ever reach it.
func groupColumn(kind string) (string, error) {
	switch kind {
	case "", GroupRule:
		return GroupRule, nil
	case GroupSession:
		return GroupSession, nil
	}
	return "", fmt.Errorf("uidata: unknown search group %q", kind)
}

// searchGroups adds one page of groups to a search answer. Groups are ordered
// by the newest matching event, so the cursor (the sequence number of that
// event in the last group) is stable while new events arrive, like the cursor
// of the activity list.
func (s *Store) searchGroups(ctx context.Context, out uiapi.SearchResults, q string, page SearchPage) (uiapi.SearchResults, error) {
	col, err := groupColumn(page.Group)
	if err != nil {
		return out, err
	}
	limit := s.limit(page.Limit)
	cond, args := Filter{Text: q}.where(s.cfg, "")
	cond += " AND " + col + " <> ''"
	if err := s.db.QueryRowContext(ctx, `SELECT count(DISTINCT `+col+`) FROM events WHERE `+cond, args...).Scan(&out.TotalGroups); err != nil {
		return out, fmt.Errorf("uidata: search groups: %w", err)
	}
	heads, next, err := s.groupHeads(ctx, col, cond, args, page.Before, limit)
	if err != nil {
		return out, err
	}
	out.NextCursor = next
	for _, g := range heads {
		g.Items, err = s.groupExamples(ctx, q, col, g.Key)
		if err != nil {
			return out, err
		}
		out.Groups = append(out.Groups, g)
	}
	return out, nil
}

// groupExamples returns the newest matching events of one group.
func (s *Store) groupExamples(ctx context.Context, q, col, key string) ([]uiapi.Event, error) {
	cond, args := Filter{Text: q}.where(s.cfg, "")
	rows, err := s.db.QueryContext(ctx, `SELECT `+eventColumns+` FROM events WHERE `+cond+` AND `+col+` = ? ORDER BY seq DESC LIMIT ?`, append(args, key, s.cfg.Search.GroupExamples)...) //nolint:gosec // G202: constants and bound placeholders
	if err != nil {
		return nil, fmt.Errorf("uidata: search examples: %w", err)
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

// groupHeads reads the groups of one page without their examples, and the
// cursor of the page after it.
func (s *Store) groupHeads(ctx context.Context, col, cond string, args []any, before, limit int) ([]uiapi.SearchGroup, string, error) {
	having, hargs := "", args
	if before > 0 {
		having, hargs = " HAVING max(seq) < ?", append(append([]any{}, args...), before)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+col+`, count(*), max(seq) FROM events WHERE `+cond+` GROUP BY `+col+having+` ORDER BY max(seq) DESC LIMIT ?`, append(hargs, limit+1)...) //nolint:gosec // G202: col is one of two constants, values are bound
	if err != nil {
		return nil, "", fmt.Errorf("uidata: search groups: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var heads []uiapi.SearchGroup
	last := 0
	for rows.Next() {
		var g uiapi.SearchGroup
		var newest int
		if err := rows.Scan(&g.Key, &g.Count, &newest); err != nil {
			return nil, "", wrap(err)
		}
		if len(heads) == limit {
			return heads, EncodeCursor(last), wrap(rows.Err())
		}
		g.Kind, last = col, newest
		heads = append(heads, g)
	}
	return heads, "", wrap(rows.Err())
}
