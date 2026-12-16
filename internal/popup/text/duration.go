package text

import "strconv"

const (
	minutesPerHour = 60
	secondsPerMin  = 60
	secondsPerDay  = 86400
)

// Duration renders a window length such as "1 hour" or "30 minutes".
func (c Catalog) Duration(minutes int) string {
	if minutes%minutesPerHour == 0 {
		n := minutes / minutesPerHour
		return c.count("duration_hour_one", "duration_hour_other", n)
	}
	return c.count("duration_minute_one", "duration_minute_other", minutes)
}

// Lifetime renders an exact lifetime such as "14 days", "2 hours" or "30 minutes".
func (c Catalog) Lifetime(seconds int) string {
	if seconds >= secondsPerDay && seconds%secondsPerDay == 0 {
		return c.count("duration_day_one", "duration_day_other", seconds/secondsPerDay)
	}
	minutes := max(1, (seconds+secondsPerMin-1)/secondsPerMin)
	return c.Duration(minutes)
}

func (c Catalog) count(one, other string, n int) string {
	key := other
	if n == 1 {
		key = one
	}
	return c.T(key, "n", strconv.Itoa(n))
}
