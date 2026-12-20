package taint

import (
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/taint/system"
)

// Store is a directory of per-session state files. It is safe for concurrent
// use by goroutines and by separate processes.
type Store struct {
	dir  string
	cfg  Config
	deps Deps
}

// New prepares dir as a state directory, creating it with the configured
// mode. It refuses a directory that is a symlink, that belongs to another user
// or that anyone can write to, because any of those lets someone else plant state.
func New(dir string, cfg Config, deps Deps) (*Store, error) {
	if dir == "" {
		return nil, fail("empty_dir")
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	s := &Store{dir: filepath.Clean(dir), cfg: cfg, deps: deps}
	if err := s.checkDir(); errors.Is(err, fs.ErrNotExist) {
		if err := deps.FS.MkdirAll(s.dir, cfg.Files.DirMode); err != nil {
			return nil, wrap("create_dir", err)
		}
		if err := s.checkDir(); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) checkDir() error {
	fi, err := s.deps.FS.Lstat(s.dir)
	if err != nil {
		return err
	}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		return msgs().WrapSentinel(ErrUnsafeDir, "symlink", "dir", s.dir)
	case !fi.IsDir():
		return msgs().WrapSentinel(ErrUnsafeDir, "not_dir", "dir", s.dir)
	}
	if reason := s.deps.Trust.Reason(fi); reason != "" {
		return msgs().WrapSentinel(ErrUnsafeDir, reason, "dir", s.dir)
	}
	return nil
}

// path maps an untrusted session id to a file. Hashing makes the name safe
// whatever the id contains (separators, dots, NUL, huge length) and keeps
// different ids from sharing a file. An empty id is valid and maps to one shared
// file, which can only taint more sessions, never fewer.
func (s *Store) path(session string) string {
	return s.pathByID(SessionID(session))
}

// pathByID is the state file of the session with the hashed file id.
func (s *Store) pathByID(id string) string {
	return filepath.Join(s.dir, id+s.cfg.Files.SessionSuffix)
}

func (s *Store) lockPath() string { return filepath.Join(s.dir, s.cfg.Files.LockName) }

// lock takes the store lock. A timeout maps to [ErrLockTimeout].
func (s *Store) lock() (func(), error) {
	unlock, err := s.deps.Locker.Lock(s.lockPath())
	if err == nil {
		return unlock, nil
	}
	if errors.Is(err, system.ErrTimeout) {
		return nil, ErrLockTimeout
	}
	return nil, wrap("lock", err)
}
