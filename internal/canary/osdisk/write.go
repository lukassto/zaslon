package osdisk

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// CreateExcl creates name and writes data. O_EXCL together with O_NOFOLLOW
// makes the create fail on anything that exists, a dangling or planted symlink
// included, so a decoy can never be written through a link. The mode is set
// explicitly because the umask only ever removes bits.
func (Disk) CreateExcl(name string, data []byte, perm fs.FileMode) error {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL|noFollow, perm) //nolint:gosec // the caller names the decoy, existing files and links are refused
	if err != nil {
		return fmt.Errorf("create %s: %w", name, err)
	}
	err = fill(f, data, perm)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

// WriteAtomic replaces name through a synced temporary file in the same
// directory, so a reader sees the old or the new content and never a mix. A
// symlink at name is replaced, not followed.
func (Disk) WriteAtomic(name string, data []byte, perm fs.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(name), "."+filepath.Base(name)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary file for %s: %w", name, err)
	}
	err = fill(tmp, data, perm)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), name)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

// fill sets the mode, writes and syncs. The mode is set after creation because
// the umask only ever removes bits, and a requested 0600 must be exactly 0600.
func fill(f *os.File, data []byte, perm fs.FileMode) error {
	err := f.Chmod(perm)
	if err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	return err //nolint:wrapcheck // the callers add the file name
}
