package taint

import (
	"errors"
	"io/fs"
	"strings"
)

// minReleasePrefix is the shortest file id prefix that Release accepts. The
// audit log keeps only a leading part of the session hash, and a prefix this
// short could not tell sessions apart.
const minReleasePrefix = 16

// Clear forgets a session's state. It is meant for a human action such as
// starting a fresh session, never for anything the agent can trigger. A
// missing state is not an error.
func (s *Store) Clear(session string) error {
	return s.ClearID(SessionID(session))
}

// ClearID forgets the state of the session whose hashed file id is id, with
// every sidecar (the secret fingerprints included). It is the one place that
// knows what belongs to a session, so `zaslon taint clear` and the dashboard
// remove exactly the same files. Callers pass an id from [SessionID] or from
// [Entry.ID], never text from a request: ClearID refuses anything that is not
// a lower case hex digest.
func (s *Store) ClearID(id string) error {
	if !isFileID(id) {
		return fail("bad_session_id")
	}
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if err := s.deps.FS.Remove(s.pathByID(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return wrap("clear", err)
	}
	for _, suffix := range s.cfg.Files.SidecarSuffixes {
		if err := s.deps.FS.Remove(s.sidecarPathByID(id, suffix)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return wrap("clear", err)
		}
	}
	return nil
}

// Release clears the one session whose file id starts with ref, the form in
// which the audit log and the dashboard know a session. It returns the full
// file id. A ref that is too short, matches no state or matches several
// sessions clears nothing and fails, so a release never reaches a session the
// person did not mean.
func (s *Store) Release(ref string) (string, error) {
	ref = strings.ToLower(ref)
	if len(ref) < minReleasePrefix || !isHex(ref) {
		return "", fail("bad_session_id")
	}
	entries, err := s.List()
	if err != nil {
		return "", err
	}
	var found string
	for _, e := range entries {
		if !strings.HasPrefix(e.ID, ref) {
			continue
		}
		if found != "" {
			return "", ErrAmbiguousSession
		}
		found = e.ID
	}
	if found == "" {
		return "", ErrNoSession
	}
	return found, s.ClearID(found)
}

// isFileID reports whether id looks like the name [SessionID] makes.
func isFileID(id string) bool { return len(id) == 64 && isHex(id) }

func isHex(s string) bool {
	return s != "" && strings.Trim(s, "0123456789abcdef") == ""
}
