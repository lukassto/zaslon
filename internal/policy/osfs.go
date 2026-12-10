package policy

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// OSFS is the [FileSystem] of the running system.
type OSFS struct{}

// EvalSymlinks implements [FileSystem].
//
// Windows does not resolve links: the guard sees the folded slash form of a
// path there ("/c/Users/me"), which the system cannot open, and resolving the
// native form would also swap a short 8.3 name for the long one, so the same
// directory would look like two. A path is judged by the way it is reached.
func (OSFS) EvalSymlinks(path string) (string, error) {
	if runtime.GOOS == "windows" {
		return "", fmt.Errorf("policy: resolve %q: links are not resolved on Windows", path)
	}
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("policy: resolve %q: %w", path, err)
	}
	return p, nil
}

// ReadFile implements [FileSystem].
func (OSFS) ReadFile(path string) ([]byte, error) {
	b, err := os.ReadFile(path) //nolint:gosec // G304: the caller names the policy file to read, that is the purpose of this adapter
	if err != nil {
		return nil, fmt.Errorf("policy: read %q: %w", path, err)
	}
	return b, nil
}

// ReadDir implements [FileSystem].
func (OSFS) ReadDir(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("policy: read directory %q: %w", path, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if e.Type()&os.ModeSymlink != 0 {
			if fi, err := os.Stat(filepath.Join(path, e.Name())); err != nil || fi.IsDir() {
				continue // a link to a directory or to nothing is no policy file
			}
		}
		names = append(names, e.Name())
	}
	return names, nil
}

// CaseInsensitive implements [FileSystem]. It is a guess by operating system
// because the file system of a mounted volume can differ, which is why the
// guard globs also match the resolved and the lower-cased path.
func (OSFS) CaseInsensitive() bool {
	return runtime.GOOS == "darwin" || runtime.GOOS == "windows"
}
