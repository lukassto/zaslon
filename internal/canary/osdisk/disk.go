// Package osdisk is the real file system behind the canary store. It lives in
// its own package so the canary core stays free of direct file access and
// tests can inject a fake.
package osdisk

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Disk implements the canary file system port on the real disk. The zero
// value is ready to use.
type Disk struct {
	// LockAttempts bounds how often Lock retries. Zero means the default.
	LockAttempts int
	// LockBackoff is the pause between attempts. Zero means the default.
	LockBackoff time.Duration
}

const (
	defaultLockAttempts = 1000
	defaultLockBackoff  = 5 * time.Millisecond
)

// lockPlan returns the retry budget of Lock. The default is about five
// seconds, because a hook must never hang the agent.
func (d Disk) lockPlan() (int, time.Duration) {
	attempts, backoff := d.LockAttempts, d.LockBackoff
	if attempts <= 0 {
		attempts = defaultLockAttempts
	}
	if backoff <= 0 {
		backoff = defaultLockBackoff
	}
	return attempts, backoff
}

// EvalSymlinks resolves symlinks in name.
func (Disk) EvalSymlinks(name string) (string, error) {
	p, err := filepath.EvalSymlinks(name)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", name, err)
	}
	return p, nil
}

// ReadDir lists entry names without following symlinks.
func (Disk) ReadDir(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", dir, err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names, nil
}

// ReadRegular reads a regular file of at most limit bytes. It never follows a
// symlink at name and never blocks on a pipe or device: the file is opened
// without blocking and its type is checked on the open descriptor.
func (Disk) ReadRegular(name string, limit int64) ([]byte, error) {
	f, err := os.OpenFile(name, os.O_RDONLY|noFollow|nonBlock, 0) //nolint:gosec // the caller names the file, symlinks are refused
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", name, err)
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file: %w", name, fs.ErrInvalid)
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes: %w", name, limit, fs.ErrInvalid)
	}
	return data, nil
}

// Remove deletes name, a symlink included, without following it.
func (Disk) Remove(name string) error {
	if err := os.Remove(name); err != nil {
		return fmt.Errorf("remove %s: %w", name, err)
	}
	return nil
}

var errNotDir = errors.New("not a directory")
