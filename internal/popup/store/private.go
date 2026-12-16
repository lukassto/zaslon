package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

const (
	// DirMode is the only mode the state directory may have.
	DirMode os.FileMode = 0o700
	// FileMode is the only mode the files in it may have.
	FileMode os.FileMode = 0o600
	// GroupOther are the permission bits that must never be set.
	GroupOther os.FileMode = 0o077
)

// ErrUnsafe is returned for a state file that is not a plain private file of this user.
var ErrUnsafe = errors.New("state file is not private")

// EnsureDir creates the state directory and narrows its mode.
func EnsureDir(dir string) error {
	if err := os.MkdirAll(dir, DirMode); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	if info, err := os.Stat(dir); err == nil && info.Mode().Perm()&GroupOther != 0 {
		if err := os.Chmod(dir, DirMode); err != nil {
			return fmt.Errorf("narrow state directory: %w", err)
		}
	}
	return nil
}

// WriteAtomic writes data with mode 0600 through a temporary file and a rename.
func WriteAtomic(dir, name string, data []byte) error {
	if err := EnsureDir(dir); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+name+"-*.tmp")
	if err != nil {
		return fmt.Errorf("temporary file: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmp.Name())
		}
	}()
	if err := tmp.Chmod(FileMode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("replace: %w", err)
	}
	ok = true
	return nil
}

// WriteJSON writes v as indented JSON, atomically, mode 0600.
func WriteJSON(dir, name string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", name, err)
	}
	return WriteAtomic(dir, name, raw)
}

// Safe checks that a file is a regular file of this user without group or
// other bits. Symlinks are refused.
func Safe(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return info.Mode().IsRegular() && ok && int(st.Uid) == os.Getuid() && info.Mode().Perm()&GroupOther == 0
}

// ReadJSON reads a JSON object written by WriteJSON. A missing or unsafe
// file gives ok false.
func ReadJSON(dir, name string) (map[string]any, bool) {
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil || !Safe(info) {
		return nil, false
	}
	raw, err := os.ReadFile(path) //nolint:gosec // path is a fixed name inside the private state directory
	if err != nil {
		return nil, false
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil || out == nil {
		return nil, false
	}
	return out, true
}
