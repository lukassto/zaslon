//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package store

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

// OwnedByUser reports whether info belongs to the user running this process.
func OwnedByUser(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}

// lockExclusive takes an exclusive advisory lock on f and gives up after wait.
// The kernel drops the lock when f is closed or the process dies, but a holder
// that is alive and stuck (a disk stall after wake) must not stop the hook from
// reporting its answer, so the wait is bounded and the caller fails open.
func lockExclusive(f *os.File, wait time.Duration) error {
	for tries := int(wait/lockPoll) + 1; ; tries-- {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return fmt.Errorf("flock: %w", err)
		}
		if tries <= 0 {
			return ErrLockBusy
		}
		time.Sleep(lockPoll)
	}
}
