//go:build !unix

package zhome

import (
	"os"
	"path/filepath"
)

// OS is the real file system. Without user ids the owner is unknown, so
// [Validate] refuses every directory on this platform.
type OS struct{}

// Lstat implements [FS].
func (OS) Lstat(path string) (Info, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return Info{}, err //nolint:wrapcheck // the caller tests for fs.ErrNotExist
	}
	return Info{Dir: fi.IsDir(), Symlink: fi.Mode()&os.ModeSymlink != 0, Perm: fi.Mode().Perm(), Owner: -1}, nil
}

// EvalSymlinks implements [FS].
func (OS) EvalSymlinks(path string) (string, error) {
	return filepath.EvalSymlinks(path) //nolint:wrapcheck // the caller maps every error to one code
}
