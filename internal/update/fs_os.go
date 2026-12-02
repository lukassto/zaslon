package update

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// OSFS is the FS of the real operating system. Errors are wrapped with %w, so
// errors.Is(err, fs.ErrExist) and friends keep working.
type OSFS struct{}

// MkdirTemp creates a private (0700) directory.
func (OSFS) MkdirTemp(dir, pattern string) (string, error) {
	p, err := os.MkdirTemp(dir, pattern)
	return p, wrapFS("create directory", err)
}

// Create makes a new file and fails if it exists.
func (OSFS) Create(name string, perm fs.FileMode) (io.WriteCloser, error) {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm) //nolint:gosec // The path is built by the installer from a validated target.
	if err != nil {
		return nil, wrapFS("create", err)
	}
	return f, nil
}

// Open opens a file for reading.
func (OSFS) Open(name string) (File, error) {
	f, err := os.Open(name) //nolint:gosec // The path is built by the installer from a validated target.
	if err != nil {
		return nil, wrapFS("open", err)
	}
	return f, nil
}

// Stat returns file info.
func (OSFS) Stat(name string) (fs.FileInfo, error) {
	i, err := os.Stat(name)
	return i, wrapFS("stat", err)
}

// Rename renames, replacing an existing file atomically where the OS allows.
func (OSFS) Rename(oldPath, newPath string) error {
	return wrapFS("rename", os.Rename(oldPath, newPath))
}

// Remove deletes a file.
func (OSFS) Remove(name string) error { return wrapFS("remove", os.Remove(name)) }

// RemoveAll deletes a tree.
func (OSFS) RemoveAll(name string) error { return wrapFS("remove", os.RemoveAll(name)) }

// Chmod sets the permission bits.
func (OSFS) Chmod(name string, mode fs.FileMode) error {
	return wrapFS("chmod", os.Chmod(name, mode))
}

// EvalSymlinks resolves symbolic links.
func (OSFS) EvalSymlinks(name string) (string, error) {
	p, err := filepath.EvalSymlinks(name)
	return p, wrapFS("resolve", err)
}

func wrapFS(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", op, err)
}
