package taint

import (
	"errors"
	"io/fs"
)

// Clear forgets a session's state. It is meant for a human action such as
// starting a fresh session, never for anything the agent can trigger. A
// missing state is not an error.
func (s *Store) Clear(session string) error {
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if err := s.deps.FS.Remove(s.path(session)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return wrap("clear", err)
	}
	for _, suffix := range s.cfg.Files.SidecarSuffixes {
		if err := s.deps.FS.Remove(s.sidecarPath(session, suffix)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return wrap("clear", err)
		}
	}
	return nil
}
