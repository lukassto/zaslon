//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package osdisk

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

const (
	// noFollow and nonBlock do not exist on this platform.
	noFollow = 0
	nonBlock = 0
)

// Lock is the portable fallback: the lock is a file only one process can
// create. A crashed holder leaves it behind, so the wait ends in an error and
// the person removes the file, which beats two writers racing silently.
func (d Disk) Lock(name string) (func(), error) {
	attempts, backoff := d.lockPlan()
	for range attempts {
		f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // the lock file lies in the checked state directory
		if err == nil {
			_ = f.Close()
			return func() { _ = os.Remove(name) }, nil
		}
		if !lockBusy(err) {
			return nil, fmt.Errorf("lock %s: %w", name, err)
		}
		time.Sleep(backoff)
	}
	return nil, fmt.Errorf("lock %s: timed out", name)
}

// lockBusy says whether a failed create means another holder has the lock.
// On Windows, creating the file while a holder is deleting it (the delete is
// pending until the last handle closes) fails with "Access is denied", which
// Go reports as fs.ErrPermission. That is a transient busy state like
// fs.ErrExist, so it is retried within the same budget. A lock directory that
// is really unwritable then ends as "timed out" after the budget.
func lockBusy(err error) bool {
	return errors.Is(err, fs.ErrExist) || errors.Is(err, fs.ErrPermission)
}

// ownedByUs is not checked where ownership has no portable meaning.
func ownedByUs(os.FileInfo) bool { return true }

// modeOK accepts any mode: permission bits are not meaningful here.
func modeOK(os.FileInfo) bool { return true }
