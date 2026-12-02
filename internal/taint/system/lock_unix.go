//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package system

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// noFollow makes opens fail on a symlink as the last path element.
const noFollow = syscall.O_NOFOLLOW

// Lock takes an exclusive advisory lock on path and returns the release
// function. flock is tied to the open file description, so the kernel drops it
// when the process dies, and two goroutines that open the file separately still
// exclude each other.
func (l Locker) Lock(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|noFollow, l.Cfg.Mode) //nolint:gosec // path is built from the validated store directory
	if err != nil {
		return nil, fmt.Errorf("open lock %s: %w", path, err)
	}
	deadline := l.Clock.Now().Add(l.Cfg.Wait)
	backoff := l.Cfg.BackoffStart
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() { _ = f.Close() }, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			_ = f.Close()
			return nil, fmt.Errorf("flock %s: %w", path, err)
		}
		if l.Clock.Now().After(deadline) {
			_ = f.Close()
			return nil, ErrTimeout
		}
		l.Clock.Sleep(backoff)
		backoff = min(backoff*2, l.Cfg.BackoffMax)
	}
}
