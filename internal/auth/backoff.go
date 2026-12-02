package auth

import "time"

// Delay is the wait after the given number of failed attempts in a row: none
// for the free ones, then base, doubled for each further failure, capped at max.
func (c Config) Delay(failures int) time.Duration {
	n := failures - c.Backoff.FreeAttempts
	if n <= 0 {
		return 0
	}
	d := c.Backoff.Base
	for i := 1; i < n; i++ {
		if d >= c.Backoff.Max/2 {
			return c.Backoff.Max
		}
		d *= 2
	}
	return min(d, c.Backoff.Max)
}
