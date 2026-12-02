//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package osdisk

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

const (
	// noFollow makes an open fail on a symlink as the last path element.
	noFollow = syscall.O_NOFOLLOW
	// nonBlock keeps an open of a FIFO from waiting for a writer.
	nonBlock = syscall.O_NONBLOCK
)

// Lock takes an exclusive advisory lock on the file at name, creating it. The
// kernel drops the lock when the process dies. A stuck holder turns into an
// error after the retry budget, because a hook must never hang the agent.
func (d Disk) Lock(name string) (func(), error) {
	f, err := os.OpenFile(name, os.O_CREATE|os.O_RDWR|noFollow, 0o600) //nolint:gosec // the lock file lies in the checked state directory
	if err != nil {
		return nil, fmt.Errorf("open lock: %w", err)
	}
	attempts, backoff := d.lockPlan()
	for range attempts {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() { _ = f.Close() }, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			break
		}
		time.Sleep(backoff)
	}
	_ = f.Close()
	return nil, fmt.Errorf("lock %s: %w", name, err)
}

func ownedByUs(fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Geteuid()
}

func modeOK(fi os.FileInfo) bool { return fi.Mode().Perm()&0o022 == 0 }
