// Package osfs is the real file system behind the small FS interfaces that
// config, trust and cli declare. It exists so that those packages stay free
// of direct file access and the composition root has one thing to inject.
package osfs

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// dirMode is the mode of directories created for Zaslon files. Only the owner
// may enter them, because they hold trust pins and configuration.
const dirMode = 0o700

// FS reads and writes files on disk.
type FS struct{}

// ReadFile reads a whole file.
func (FS) ReadFile(name string) ([]byte, error) {
	data, err := os.ReadFile(name) //nolint:gosec // reading the file the caller names is the purpose
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return data, nil
}

// WriteFile writes a file atomically: the data goes to a temporary file in the
// same directory, is synced and renamed over the target, so a crash leaves the
// old or the new content. A symlink at name is replaced, not followed, so a
// planted link cannot redirect the write.
func (FS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	dir := filepath.Dir(name)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(name)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary file in %s: %w", dir, err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // no-op after a successful rename
	err = writeSync(tmp, data, perm)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := os.Rename(tmp.Name(), name); err != nil {
		return fmt.Errorf("replace %s: %w", name, err)
	}
	return nil
}

// writeSync writes, sets the mode and syncs. All three always run and their
// errors are joined, so a failed step never hides another one.
func writeSync(f *os.File, data []byte, perm fs.FileMode) error {
	_, werr := f.Write(data)
	return errors.Join(werr, f.Chmod(perm), f.Sync())
}

// ReadDir lists a directory, sorted by file name.
func (FS) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := os.ReadDir(name)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", name, err)
	}
	return entries, nil
}

// Stat describes a file and follows symlinks.
func (FS) Stat(name string) (fs.FileInfo, error) {
	info, err := os.Stat(name)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", name, err)
	}
	return info, nil
}

// Lstat describes a file and does not follow a symlink.
func (FS) Lstat(name string) (fs.FileInfo, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return nil, fmt.Errorf("lstat %s: %w", name, err)
	}
	return info, nil
}

// EvalSymlinks resolves every symlink in name.
func (FS) EvalSymlinks(name string) (string, error) {
	resolved, err := filepath.EvalSymlinks(name)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", name, err)
	}
	return resolved, nil
}

// MkdirAll creates a directory and its parents with the given mode.
func (FS) MkdirAll(name string, perm fs.FileMode) error {
	if err := os.MkdirAll(name, perm); err != nil {
		return fmt.Errorf("create %s: %w", name, err)
	}
	return nil
}

// Chmod changes the mode of a file.
func (FS) Chmod(name string, perm fs.FileMode) error {
	if err := os.Chmod(name, perm); err != nil {
		return fmt.Errorf("chmod %s: %w", name, err)
	}
	return nil
}

// Rename moves a file, replacing the target.
func (FS) Rename(oldName, newName string) error {
	if err := os.Rename(oldName, newName); err != nil {
		return fmt.Errorf("rename %s: %w", oldName, err)
	}
	return nil
}

// Remove deletes a file or an empty directory.
func (FS) Remove(name string) error {
	if err := os.Remove(name); err != nil {
		return fmt.Errorf("remove %s: %w", name, err)
	}
	return nil
}

// WriteFileExcl creates a new file and fails with an error that matches
// fs.ErrExist when the name is taken, so an existing file is never replaced.
func (FS) WriteFileExcl(name string, data []byte, perm fs.FileMode) error {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm) //nolint:gosec // G304: the caller names the file, the exclusive flag is the point
	if err != nil {
		return fmt.Errorf("create %s: %w", name, err)
	}
	_, werr := f.Write(data)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return fmt.Errorf("write %s: %w", name, werr)
	}
	return nil
}

// CanWrite reports whether the process can create files in dir, or in the
// nearest existing parent when dir does not exist yet. It tries it for real
// with a temporary file that is removed again, because permission bits alone
// do not show access control lists, read-only mounts or file flags. It never
// asks for more rights.
func (FS) CanWrite(dir string) error {
	probe := dir
	for {
		info, err := os.Stat(probe)
		if err == nil {
			if !info.IsDir() {
				return fmt.Errorf("%s is not a directory", probe)
			}
			break
		}
		parent := filepath.Dir(probe)
		if !errors.Is(err, fs.ErrNotExist) || parent == probe {
			return fmt.Errorf("check %s: %w", probe, err)
		}
		probe = parent
	}
	tmp, err := os.CreateTemp(probe, ".zaslon-write-check-*")
	if err != nil {
		return fmt.Errorf("write check in %s: %w", probe, err)
	}
	name := tmp.Name()
	cerr := tmp.Close()
	rerr := os.Remove(name)
	return errors.Join(cerr, rerr)
}

// ReadDirNames lists the entry names of a directory. A missing path returns
// an error that matches fs.ErrNotExist, a path that is not a directory
// returns the operating system error.
func (FS) ReadDirNames(name string) ([]string, error) {
	entries, err := os.ReadDir(name)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", name, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, nil
}

// Open opens a file for streaming reads, for callers that must not load a
// large file into memory.
func (FS) Open(name string) (io.ReadCloser, error) {
	f, err := os.Open(name) //nolint:gosec // reading the file the caller names is the purpose
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}
	return f, nil
}

// ReadDirN lists at most n entries of a directory, in directory order, and
// never reads the rest. It lets a caller with an entry cap look at a huge
// directory without loading it.
func (FS) ReadDirN(name string, n int) ([]fs.DirEntry, error) {
	f, err := os.Open(name) //nolint:gosec // listing the directory the caller names is the purpose
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}
	defer func() { _ = f.Close() }()
	entries, err := f.ReadDir(n)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("list %s: %w", name, err)
	}
	return entries, nil
}

// AppendFile adds data to the end of a file in one write and creates the file
// with perm when it is missing. One write of a short line keeps the lines of
// processes that append at the same time whole.
func (FS) AppendFile(name string, data []byte, perm fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(name), dirMode); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(name), err)
	}
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_APPEND, perm) //nolint:gosec // G304: the caller names the log
	if err != nil {
		return fmt.Errorf("open %s: %w", name, err)
	}
	_, werr := f.Write(data)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return fmt.Errorf("append %s: %w", name, werr)
	}
	return nil
}
