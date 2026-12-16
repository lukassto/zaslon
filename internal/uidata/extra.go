package uidata

import (
	"context"
	"fmt"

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
