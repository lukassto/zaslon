package system

import (
	"io/fs"
	"time"
)

// LockConfig times the advisory lock.
type LockConfig struct {
	// Wait bounds how long a process waits for the lock. A hook must never
	// hang the agent, so a stuck holder turns into an error the caller handles.
	Wait time.Duration
	// BackoffStart and BackoffMax shape the polling of the flock based lock.
	BackoffStart, BackoffMax time.Duration
	// StaleAfter is the age from which the portable fallback treats a lock
	// file as abandoned. Poll is its polling interval.
	StaleAfter, Poll time.Duration
	// Mode is the permission of the lock file.
	Mode fs.FileMode
}

// Timer is the time source and the wait of a [Locker]. [Clock] is the real one.
type Timer interface {
	Now() time.Time
	Sleep(d time.Duration)
}

// Locker takes advisory locks on files. Clock supplies time and waiting, so
// tests do not wait for real.
type Locker struct {
	Cfg   LockConfig
	Clock Timer
}
