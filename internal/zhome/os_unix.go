//go:build unix

package zhome

import (
	"os"
	"path/filepath"
	"syscall"
)

// OS is the real file system.
type OS struct{}

// Lstat implements [FS].
func (OS) Lstat(path string) (Info, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return Info{}, err //nolint:wrapcheck // the caller tests for fs.ErrNotExist
	}
	info := Info{Dir: fi.IsDir(), Symlink: fi.Mode()&os.ModeSymlink != 0, Perm: fi.Mode().Perm(), Owner: -1}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		info.Owner = int(st.Uid)
	}
	return info, nil
}

// EvalSymlinks implements [FS].
func (OS) EvalSymlinks(path string) (string, error) {
	return filepath.EvalSymlinks(path) //nolint:wrapcheck // the caller maps every error to one code
}
