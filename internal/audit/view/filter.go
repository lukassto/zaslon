package view

import (
	"time"

	"github.com/lukassto/zaslon/internal/audit"
)

// Filter selects entries. A zero field matches everything.
type Filter struct {
	// Since drops entries older than this instant, Until entries at or after it.
	Since, Until        time.Time
	Rule, Verdict, Tool string
	// Session is the stored session hash, see [audit.HashSession].
	Session string
	// Monitored keeps only entries whose verdict was observed, not enforced.
	Monitored bool
}

// Match reports whether e passes the filter. layout parses Entry.Time.
func (f Filter) Match(e audit.Entry, layout string) bool {
	switch {
	case f.Rule != "" && e.Rule != f.Rule,
		f.Verdict != "" && e.Verdict != f.Verdict,
		f.Tool != "" && e.Tool != f.Tool,
		f.Session != "" && e.Session != f.Session,
		f.Monitored && !e.Monitored:
		return false
	}
	if f.Since.IsZero() && f.Until.IsZero() {
		return true
	}
	t, err := time.Parse(layout, e.Time)
	return err == nil && !t.Before(f.Since) && (f.Until.IsZero() || t.Before(f.Until))
}

// Select returns the entries that match, newest last, and only the last
// limit of them when limit is positive.
func Select(entries []audit.Entry, f Filter, layout string, limit int) []audit.Entry {
	var out []audit.Entry
	for _, e := range entries {
		if f.Match(e, layout) {
			out = append(out, e)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}
