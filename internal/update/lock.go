package update

import (
	"errors"
	"io/fs"
	"time"
)

// locker serializes updates of one target. The lock is a file created with
// O_EXCL next to the target, so two processes cannot both hold it. A lock file
// older than stale is a leftover of a crashed run and is taken over.
type locker struct {
	fs    FS
	clock Clock
	stale time.Duration
}

// acquire returns the release function. A held fresh lock is ErrLocked.
func (l locker) acquire(path string) (func(), error) {
	for attempt := 0; attempt < 2; attempt++ {
		w, err := l.fs.Create(path, lockPerm)
		if err == nil {
			_ = w.Close()
			return func() { _ = l.fs.Remove(path) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, newErr(err, "error.lock_failed")
		}
		if !l.takeOverStale(path) {
			break
		}
	}
	return nil, newErr(ErrLocked, "error.locked")
}

func (l locker) takeOverStale(path string) bool {
	info, err := l.fs.Stat(path)
	if err != nil || l.clock.Now().Sub(info.ModTime()) < l.stale {
		return false
	}
	return l.fs.Remove(path) == nil
}
