package secrets

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// FileSystem is what CredentialPath needs from the operating system to see
// through symlinks. It is an interface so tests and sandboxes can supply their
// own view of the disk.
type FileSystem interface {
	// EvalSymlinks resolves every symlink of path, like filepath.EvalSymlinks.
	EvalSymlinks(path string) (string, error)
	// Getwd returns the working directory that relative paths are read against.
	Getwd() (string, error)
}

// osFileSystem is the real disk. It asks for the working directory once: the
// hook is a short process that never changes directory, and every path of a
// call would otherwise repeat the same system call.
type osFileSystem struct {
	once sync.Once
	wd   string
	err  error
}

func (*osFileSystem) EvalSymlinks(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("eval symlinks: %w", err)
	}
	return resolved, nil
}

func (f *osFileSystem) Getwd() (string, error) {
	f.once.Do(func() {
		wd, err := os.Getwd()
		if err != nil {
			f.err = fmt.Errorf("getwd: %w", err)
			return
		}
		f.wd = wd
	})
	return f.wd, f.err
}
