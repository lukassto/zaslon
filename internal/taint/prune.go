package taint

import (
	"encoding/hex"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"time"
)

// Prune deletes session files not modified for maxAge and returns how many it
// removed. Leftover temporary files of crashed writers are removed as well but
// not counted. Mark refreshes the modification time even when nothing changes,
// but a session that makes no marking call for maxAge loses its taint, so choose
// maxAge far above the longest realistic session (weeks, not hours).
func (s *Store) Prune(maxAge time.Duration) (int, error) {
	if maxAge < 0 {
		return 0, fail("negative_age")
	}
	unlock, err := s.lock()
	if err != nil {
		return 0, err
	}
	defer unlock()
	entries, err := s.deps.FS.ReadDir(s.dir)
	if err != nil {
		return 0, wrap("list", err)
	}
	cutoff := s.deps.Clock.Now().Add(-maxAge)
	var removed int
	var errs []error
	for _, e := range entries {
		n, err := s.pruneEntry(e, cutoff)
		removed += n
		if err != nil {
			errs = append(errs, err)
		}
	}
	return removed, errors.Join(errs...)
}

// pruneEntry removes one directory entry if it is an old state or temporary
// file. It returns 1 when a state file was removed.
func (s *Store) pruneEntry(e fs.DirEntry, cutoff time.Time) (int, error) {
	name := e.Name()
	isSession := s.isSessionFile(name)
	if !isSession && !s.isSidecarFile(name) && !strings.HasPrefix(name, s.cfg.Files.TmpPrefix) {
		return 0, nil
	}
	fi, err := e.Info() // lstat, so a symlink is removed and never followed
	if err != nil || !fi.ModTime().Before(cutoff) {
		return 0, nil //nolint:nilerr // an entry that vanished or is recent is simply skipped
	}
	if err := s.deps.FS.Remove(filepath.Join(s.dir, name)); err != nil {
		return 0, wrap("clear", err)
	}
	if isSession {
		return 1, nil
	}
	return 0, nil
}

// isSessionFile matches the name of a state file: 64 lower case hex digits and the configured suffix.
func (s *Store) isSessionFile(name string) bool {
	return hasDigestName(name, s.cfg.Files.SessionSuffix)
}

// isSidecarFile matches the name of a sidecar file: the session digest and one
// of the configured sidecar suffixes.
func (s *Store) isSidecarFile(name string) bool {
	for _, suffix := range s.cfg.Files.SidecarSuffixes {
		if hasDigestName(name, suffix) {
			return true
		}
	}
	return false
}

func hasDigestName(name, suffix string) bool {
	digest, ok := strings.CutSuffix(name, suffix)
	if !ok || len(digest) != hex.EncodedLen(32) {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil && digest == strings.ToLower(digest)
}
