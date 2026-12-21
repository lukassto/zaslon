package taint

import "time"

// Flags says why a session may be the one that holds work back.
type Flags struct {
	// Blocked is set when a call of the session was asked or denied because of
	// the taint within Config.List.BlockedWindow.
	Blocked bool
	// Secret is set when the session holds a secret that it read.
	Secret bool
}

// Any reports whether a flag is set.
func (f Flags) Any() bool { return f.Blocked || f.Secret }

// FlagsOf computes the flags of an entry at time now.
func (s *Store) FlagsOf(e Entry, now time.Time) Flags {
	var f Flags
	if !e.State.Blocked.IsZero() && now.Sub(e.State.Blocked) <= s.cfg.List.BlockedWindow {
		f.Blocked = true
	}
	for _, src := range e.State.Sources {
		if src.Kind == s.cfg.List.SecretKind {
			f.Secret = true
		}
	}
	return f
}

// IsRecent reports whether the session was marked within Config.List.RecentWindow.
// A damaged file is always recent: a person has to see it.
func (s *Store) IsRecent(e Entry, now time.Time) bool {
	return e.Err != nil || now.Sub(e.Modified) <= s.cfg.List.RecentWindow
}

// Recent keeps the entries that are recent at time now, in their order.
func (s *Store) Recent(entries []Entry, now time.Time) []Entry {
	var out []Entry
	for _, e := range entries {
		if s.IsRecent(e, now) {
			out = append(out, e)
		}
	}
	return out
}

// Candidates keeps the recent entries that a person may want to release: those
// of the highest tier and those with a flag, in their order.
func (s *Store) Candidates(entries []Entry, now time.Time) []Entry {
	var out []Entry
	for _, e := range s.Recent(entries, now) {
		if e.Err != nil || e.State.Tier == TierUntrusted || s.FlagsOf(e, now).Any() {
			out = append(out, e)
		}
	}
	return out
}

// RecentWindow is how long ago a session may have been marked to count as recent.
func (s *Store) RecentWindow() time.Duration { return s.cfg.List.RecentWindow }
