package audit

import (
	"os"
	"path/filepath"
	"sync"
)

// Log appends to one log file. It is safe for concurrent use by goroutines and,
// through the file lock, by separate processes.
type Log struct {
	path string
	cfg  Config
	deps Deps

	mu       sync.Mutex
	lastHash string
	lastInfo os.FileInfo
}

// New prepares the log at path: it creates the directory with the configured
// mode and the file with the file mode, refuses a symlink in place of either,
// and reads the last line so that a damaged tail shows up now. It does not
// change the file.
func New(path string, cfg Config, deps Deps) (*Log, error) {
	if path == "" {
		return nil, fail("empty_path")
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	l := newLog(filepath.Clean(path), cfg, deps)
	if err := deps.FS.MkdirAll(filepath.Dir(l.path), cfg.Files.DirMode); err != nil {
		return nil, wrap("create_dir", err)
	}
	if err := l.checkNotSymlink(filepath.Dir(l.path)); err != nil {
		return nil, err
	}
	unlock, err := l.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	f, err := deps.FS.OpenLog(l.path, cfg.Files.FileMode)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	if _, err := l.readHead(f, false); err != nil {
		return nil, err
	}
	return l, nil
}

func newLog(path string, cfg Config, deps Deps) *Log { return &Log{path: path, cfg: cfg, deps: deps} }

// checkNotSymlink fails when path exists and is a symlink.
func (l *Log) checkNotSymlink(path string) error {
	fi, err := l.deps.FS.Lstat(path)
	if err != nil {
		return wrap("stat_log", err)
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fail("symlink", "path", path)
	}
	return nil
}

func (l *Log) lockPath() string { return l.path + l.cfg.Files.LockSuffix }

// lock takes the lock next to the log. A timeout maps to [ErrLockTimeout].
func (l *Log) lock() (func(), error) { return takeLock(l.deps.Locker, l.lockPath()) }
