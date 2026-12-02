//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package system

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// noFollow is zero where O_NOFOLLOW does not exist.
const noFollow = 0

// contended reports whether a failed create means that another process holds,
// or is just releasing, the lock. Windows answers "access denied" instead of
// "exists" while the previous holder's file is still being deleted, so a
// permission error counts as contention here and ends in ErrTimeout when it
// does not go away, which is as strict as any other failure.
func contended(err error) bool {
	return errors.Is(err, fs.ErrExist) || errors.Is(err, fs.ErrPermission)
}

// Lock is the portable fallback: the lock is the existence of a file that
// only one process can create. A crashed holder leaves the file behind, so a
// lock file older than StaleAfter is treated as abandoned. Critical sections
// are a few milliseconds, which makes that safe.
func (l Locker) Lock(path string) (func(), error) {
	deadline := l.Clock.Now().Add(l.Cfg.Wait)
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, l.Cfg.Mode) //nolint:gosec // path is built from the validated store directory
		if err == nil {
			_ = f.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		if !contended(err) {
			return nil, fmt.Errorf("create lock %s: %w", path, err)
		}
		if fi, serr := os.Stat(path); serr == nil && l.Clock.Now().Sub(fi.ModTime()) > l.Cfg.StaleAfter {
			_ = os.Remove(path)
			continue
		}
		if l.Clock.Now().After(deadline) {
			return nil, ErrTimeout
		}
		l.Clock.Sleep(l.Cfg.Poll)
	}
}
