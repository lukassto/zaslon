// Package system holds the adapters that touch the real machine for taint and
// audit: the clock, the file system, advisory file locks and the ownership
// check of a directory. They are the only place in these packages that reads
// the time or opens files directly; everything else receives them as
// interfaces, so tests and other hosts can swap them.
package system

import "time"

// Clock reads and waits on the real clock.
type Clock struct{}

// Now returns the current time.
func (Clock) Now() time.Time {
	return time.Now() //nolint:forbidigo // this adapter is the single place that reads the real clock
}

// Sleep pauses for d.
func (Clock) Sleep(d time.Duration) { time.Sleep(d) }
