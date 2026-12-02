package system

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"
)

// FS is the real file system. Errors keep the cause reachable with errors.Is.
type FS struct{}

// Lstat describes name without following a final symlink.
func (FS) Lstat(name string) (fs.FileInfo, error) {
	fi, err := os.Lstat(name)
	if err != nil {
		return nil, fmt.Errorf("lstat %s: %w", name, err)
	}
	return fi, nil
}

// MkdirAll creates dir and parents with mode perm.
func (FS) MkdirAll(dir string, perm fs.FileMode) error {
	if err := os.MkdirAll(dir, perm); err != nil {
		return fmt.Errorf("mkdir %s: %w", dir, err)
	}
	return nil
}

// ReadLimited reads at most limit+1 bytes of name, so the caller can tell
// "exactly at the limit" from "over it".
func (FS) ReadLimited(name string, limit int64) ([]byte, error) {
	f, err := os.Open(name) //nolint:gosec // callers pass names inside a directory they validated
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return data, nil
}

// ReplaceFile stores data as name atomically: a temporary file in dir, fsync,
// rename. The rename is atomic only within one file system, hence the same directory.
func (FS) ReplaceFile(dir, tmpPrefix, name string, data []byte) error {
	tmp, err := os.CreateTemp(dir, tmpPrefix+"*")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmpName, name)
	}
	if err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

// Remove deletes name. A missing file is reported as fs.ErrNotExist.
func (FS) Remove(name string) error {
	if err := os.Remove(name); err != nil {
		return fmt.Errorf("remove %s: %w", name, err)
	}
	return nil
}

// ReadDir lists a directory.
func (FS) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := os.ReadDir(name)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", name, err)
	}
	return entries, nil
}

// Touch sets the access and modification time of name.
func (FS) Touch(name string, at time.Time) error {
	if err := os.Chtimes(name, at, at); err != nil {
		return fmt.Errorf("touch %s: %w", name, err)
	}
	return nil
}

// Open opens name for reading.
func (FS) Open(name string) (io.ReadCloser, error) {
	f, err := os.Open(name) //nolint:gosec // reading the file named by the caller is the purpose
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}
	return f, nil
}
