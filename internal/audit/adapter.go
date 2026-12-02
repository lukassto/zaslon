package audit

import (
	"errors"
	"io"
	"io/fs"
	"os"

	"github.com/lukassto/zaslon/internal/taint/system"
)

// sysFS adapts the real file system to [FS]: it returns the package's own
// errors for the cases the log must tell apart.
type sysFS struct{ system.FS }

func (s sysFS) Open(name string) (io.ReadCloser, error) {
	f, err := s.FS.Open(name)
	return f, wrap("open_log", err)
}

func (s sysFS) OpenLog(name string, perm fs.FileMode) (File, error) {
	f, err := s.FS.OpenLog(name, perm)
	switch {
	case errors.Is(err, system.ErrSymlink):
		return nil, fail("symlink", "path", name)
	case errors.Is(err, system.ErrNotRegular):
		return nil, fail("not_regular")
	case err != nil:
		return nil, wrap("open_log", err)
	}
	return endWriter{f}, nil
}

// endWriter writes at the end of the file whatever the platform does with
// O_APPEND: on Windows the log is opened without it so that a torn line can be
// truncated, and the log lock keeps other writers away between the seek and the write.
type endWriter struct{ *os.File }

func (w endWriter) Write(p []byte) (int, error) {
	if _, err := w.Seek(0, io.SeekEnd); err != nil {
		return 0, err //nolint:wrapcheck // the log wraps write errors with the step
	}
	return w.File.Write(p) //nolint:wrapcheck // the log wraps write errors with the step
}

func (sysFS) Exists(err error) bool { return system.IsExist(err) }

// SystemDeps wires the real clock, file system and locks.
func SystemDeps(cfg Config) Deps {
	clock := system.Clock{}
	l := cfg.Locks
	return Deps{
		Clock: clock,
		FS:    sysFS{},
		Locker: system.Locker{
			Cfg:   system.LockConfig{Wait: l.Wait, BackoffStart: l.BackoffStart, BackoffMax: l.BackoffMax, StaleAfter: l.StaleAfter, Poll: l.Poll, Mode: cfg.Files.FileMode},
			Clock: clock,
		},
	}
}
