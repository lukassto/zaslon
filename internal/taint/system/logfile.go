package system

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// OpenLog opens name for reading its tail and appending, with the append mode
// of the platform (see appendFlag), creating it with
// mode perm. A symlink or a file that is not regular is refused: a link could
// aim the log at a file somebody wants overwritten or truncated.
func (FS) OpenLog(name string, perm fs.FileMode) (*os.File, error) {
	if fi, err := os.Lstat(name); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
		return nil, ErrSymlink
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_RDWR|appendFlag|noFollow, perm) //nolint:gosec // the caller names the log
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}
	fi, err := f.Stat()
	if err == nil && !fi.Mode().IsRegular() {
		err = ErrNotRegular
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// CreateExclusive writes data to a new file that must not exist yet, so a
// planted file or link is never written through, and syncs it.
func (FS) CreateExclusive(name string, data []byte, perm fs.FileMode) error {
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm) //nolint:gosec // the caller names the file
	if err != nil {
		return fmt.Errorf("create %s: %w", name, err)
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

// Link gives oldname a second name.
func (FS) Link(oldname, newname string) error {
	if err := os.Link(oldname, newname); err != nil {
		return fmt.Errorf("link %s: %w", newname, err)
	}
	return nil
}

// Rename moves oldname over newname atomically.
func (FS) Rename(oldname, newname string) error {
	if err := os.Rename(oldname, newname); err != nil {
		return fmt.Errorf("rename %s: %w", newname, err)
	}
	return nil
}

// IsExist reports whether err means that a file already exists.
func IsExist(err error) bool { return errors.Is(err, fs.ErrExist) }

// IsSymlink reports whether fi describes a symlink.
func IsSymlink(fi fs.FileInfo) bool { return fi.Mode()&fs.ModeSymlink != 0 }
