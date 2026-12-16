package uiapp

import (
	"time"

	"github.com/lukassto/zaslon/internal/messages"
)

// agoText words how long ago a time was, in the unit that reads best.
func agoText(msg messages.Messages, t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return msg.Text("ui.time.now")
	case d < time.Hour:
		return msg.Text("ui.time.min_ago", "n", itoa(int(d/time.Minute)))
	case d < 24*time.Hour:
		return msg.Text("ui.time.hour_ago", "n", itoa(int(d/time.Hour)))
	}
	return msg.Text("ui.time.day_ago", "n", itoa(int(d/(24*time.Hour))))
}

// leftText words the time that remains, in minutes or hours and minutes.
func leftText(msg messages.Messages, seconds int) string {
	m := max(1, (seconds+59)/60)
	if m < 60 {
		return msg.Text("ui.time.left_min", "n", itoa(m))
	}
	return msg.Text("ui.time.left_hm", "h", itoa(m/60), "m", itoa(m%60))
}

// parseTime reads an RFC 3339 time, the zero time when it does not parse.
func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}
