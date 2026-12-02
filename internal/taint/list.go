package taint

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"time"
)

// Entry is one session file as a human inspects it. It carries the hashed file
// id and never the session id, which the store cannot recover.
type Entry struct {
	// ID is the SHA-256 of the session id, the file name without its suffix.
	ID string
	// State is the content of the file. For a damaged file it is the
	// pessimistic state and Err says why.
	State State
	// Err is non-nil when the file cannot be trusted. It satisfies errors.Is(err, ErrCorrupt) for content problems.
	Err error
	// Modified is when the session was last marked, the file's modification time.
	Modified time.Time
}

// List returns every session file of the directory, newest first. A file that
// cannot be read is listed with Err set instead of being skipped, so a damaged
// state is visible to the human who looks for it.
func (s *Store) List() ([]Entry, error) {
	entries, err := s.deps.FS.ReadDir(s.dir)
	if err != nil {
		return nil, wrap("list", err)
	}
	var out []Entry
	for _, e := range entries {
		if !s.isSessionFile(e.Name()) {
			continue
		}
		if en, ok := s.entry(filepath.Join(s.dir, e.Name())); ok {
			out = append(out, en)
		}
	}
	slices.SortStableFunc(out, func(a, b Entry) int { return b.Modified.Compare(a.Modified) })
	return out, nil
}

// Inspect returns the entry of one session id. ok is false when the session has no state.
func (s *Store) Inspect(session string) (Entry, bool) {
	return s.entry(s.path(session))
}

// entry reads one file. ok is false when it vanished meanwhile.
func (s *Store) entry(path string) (Entry, bool) {
	fi, err := s.deps.FS.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Entry{}, false
	}
	en := Entry{ID: s.fileID(path)}
	if err != nil {
		en.State, en.Err = failedState(), wrap("inspect", err)
		return en, true
	}
	en.Modified = fi.ModTime()
	st, err := s.read(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Entry{}, false
	}
	if err != nil {
		st = failedState()
	}
	en.State, en.Err = st, err
	return en, true
}

func (s *Store) fileID(path string) string {
	name := filepath.Base(path)
	return name[:len(name)-len(s.cfg.Files.SessionSuffix)]
}

// ClearAll removes every session file and its sidecar files and returns how
// many session files it removed. Like
// [Store.Clear] it is a human action. Temporary files and the lock stay.
func (s *Store) ClearAll() (int, error) {
	unlock, err := s.lock()
	if err != nil {
		return 0, err
	}
	defer unlock()
	entries, err := s.deps.FS.ReadDir(s.dir)
	if err != nil {
		return 0, wrap("list", err)
	}
	var removed int
	var errs []error
	for _, e := range entries {
		session := s.isSessionFile(e.Name())
		if !session && !s.isSidecarFile(e.Name()) {
			continue
		}
		switch err := s.deps.FS.Remove(filepath.Join(s.dir, e.Name())); {
		case err == nil && session:
			removed++
		case err == nil: // a sidecar is not counted
		case !errors.Is(err, fs.ErrNotExist):
			errs = append(errs, wrap("clear", err))
		}
	}
	return removed, errors.Join(errs...)
}

// SessionID returns the hashed file id of a session id, the name List shows.
func SessionID(session string) string {
	sum := sha256.Sum256([]byte(session))
	return hex.EncodeToString(sum[:])
}
