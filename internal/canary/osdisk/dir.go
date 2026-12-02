package osdisk

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// CheckDir fails unless dir is a real directory, owned by the current user and
// not writable by anyone else. Any of those could let someone else plant state.
func (Disk) CheckDir(dir string) error {
	fi, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("inspect %s: %w", dir, err)
	}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		return fmt.Errorf("%s is a symlink: %w", dir, fs.ErrInvalid)
	case !fi.IsDir():
		return fmt.Errorf("%s is %w: %w", dir, errNotDir, fs.ErrInvalid)
	case !modeOK(fi):
		return fmt.Errorf("%s is writable by others: %w", dir, fs.ErrInvalid)
	case !ownedByUs(fi):
		return fmt.Errorf("%s belongs to another user: %w", dir, fs.ErrInvalid)
	}
	return nil
}

// MakeDir creates dir with perm, including missing parents, then checks it.
func (d Disk) MakeDir(dir string, perm fs.FileMode) error {
	if err := d.CheckDir(dir); err == nil {
		return nil
	}
	if err := os.MkdirAll(dir, perm); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	return d.CheckDir(filepath.Clean(dir))
}
