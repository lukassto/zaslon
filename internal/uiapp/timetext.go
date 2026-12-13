package uiapp

import (
	"time"
)

// agoText words how long ago a time was, in the unit that reads best.
func (b *Backend) agoText(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return b.deps.Msg.Text("ui.time.now")
	case d < time.Hour:
		return b.deps.Msg.Text("ui.time.min_ago", "n", itoa(int(d/time.Minute)))
	case d < 24*time.Hour:
		return b.deps.Msg.Text("ui.time.hour_ago", "n", itoa(int(d/time.Hour)))
	}
	return b.deps.Msg.Text("ui.time.day_ago", "n", itoa(int(d/(24*time.Hour))))
}

// leftText words the time that remains, in minutes or hours and minutes.
func (b *Backend) leftText(seconds int) string {
	m := max(1, (seconds+59)/60)
	if m < 60 {
		return b.deps.Msg.Text("ui.time.left_min", "n", itoa(m))
	}
	return b.deps.Msg.Text("ui.time.left_hm", "h", itoa(m/60), "m", itoa(m%60))
}

// parseTime reads an RFC 3339 time, the zero time when it does not parse.
func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}
