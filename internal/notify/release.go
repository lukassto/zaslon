package notify

import "time"

// ReleaseEnd is the end of a scoped release, in the plain data a flush needs.
// The caller reads it from the approvals file.
type ReleaseEnd struct {
	// ID is the approval id. It only keys the announcement and is never sent.
	ID string
	// Project is the base name of the released directory, empty for a session.
	Project string
	// Expires is the end of the release.
	Expires time.Time
}

// Announcement is an event that a flush creates itself, with the time after
// which it need not be remembered.
type Announcement struct {
	Event Event
	Until time.Time
}

// ReleaseAnnouncements lists the releases that end within lead, as events of
// the kind release_expiring. The same release always gives the same event id,
// so a flush announces it once.
func ReleaseAnnouncements(cfg Config, now time.Time, lead time.Duration, ends []ReleaseEnd) []Announcement {
	f := NewFields(cfg)
	var out []Announcement
	for _, r := range ends {
		if !r.Expires.After(now) || r.Expires.Sub(now) > lead {
			continue
		}
		ev := Event{ID: KeyedID(r.Expires, r.ID), Kind: KindReleaseExpiring, Project: f.Project(r.Project), At: now.UTC()}
		out = append(out, Announcement{Event: ev, Until: r.Expires})
	}
	return out
}
