package taint

import (
	"errors"
	"io/fs"
)

// Get returns the state of a session. A missing state is the zero State and no
// error. If the state cannot be read or trusted, Get returns a tainted
// [TierUntrusted] State together with the error, see the package comment.
func (s *Store) Get(session string) (State, error) {
	st, err := s.read(s.path(session))
	if errors.Is(err, fs.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return failedState(), err
	}
	if s.decayDue(st, s.deps.Clock.Now()) {
		return s.decay(s.path(session))
	}
	return st, nil
}

// read loads and validates one state file. Content problems wrap [ErrCorrupt].
func (s *Store) read(path string) (State, error) {
	fi, err := s.deps.FS.Lstat(path)
	if err != nil {
		return State{}, err
	}
	if !fi.Mode().IsRegular() {
		return State{}, corrupt("not_regular")
	}
	data, err := s.deps.FS.ReadLimited(path, s.cfg.Limits.MaxFileSize)
	if err != nil {
		return State{}, err
	}
	return s.decode(data)
}
