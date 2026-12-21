package taint

import (
	"errors"
	"io/fs"
)

// Block records that a call of the session got an ask or deny because of its
// taint, so `zaslon taint list` can show which session holds work back. A
// session without state has nothing to mark and is left alone. Like Mark it
// rewrites the state only when the stored time is older than
// Config.Limits.LastMarkGap, so a loop of blocked calls costs a write a minute.
func (s *Store) Block(session string) error {
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	path := s.path(session)
	st, err := s.read(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	}
	now := s.deps.Clock.Now()
	if !st.Blocked.IsZero() && now.Sub(st.Blocked) < s.cfg.Limits.LastMarkGap {
		return nil
	}
	st.Blocked = now.UTC()
	return s.write(path, st)
}
