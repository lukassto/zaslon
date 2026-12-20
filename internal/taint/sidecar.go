package taint

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
)

// sidecarPath is the file of one sidecar of a session.
func (s *Store) sidecarPath(session, suffix string) string {
	return s.sidecarPathByID(SessionID(session), suffix)
}

// sidecarPathByID is the sidecar of the session with the hashed file id.
func (s *Store) sidecarPathByID(id, suffix string) string {
	return filepath.Join(s.dir, id+suffix)
}

// checkSuffix refuses a suffix that the configuration does not list, so a
// caller cannot make the store write a file that Prune and Clear would not know.
func (s *Store) checkSuffix(suffix string) error {
	if !slices.Contains(s.cfg.Files.SidecarSuffixes, suffix) {
		return fail("bad_sidecar")
	}
	return nil
}

// ReadSidecar returns the content of a session's sidecar file, or nil when
// there is none. A file that is not regular or larger than the limit is
// reported as [ErrCorrupt].
func (s *Store) ReadSidecar(session, suffix string) ([]byte, error) {
	if err := s.checkSuffix(suffix); err != nil {
		return nil, err
	}
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	return s.readSidecar(s.sidecarPath(session, suffix))
}

func (s *Store) readSidecar(path string) ([]byte, error) {
	fi, err := s.deps.FS.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, wrap("sidecar", err)
	}
	if !fi.Mode().IsRegular() {
		return nil, corrupt("not_regular")
	}
	data, err := s.deps.FS.ReadLimited(path, s.cfg.Limits.MaxSidecar)
	if err != nil {
		return nil, wrap("sidecar", err)
	}
	if int64(len(data)) > s.cfg.Limits.MaxSidecar {
		return nil, corrupt("too_large", "limit", itoa(int(s.cfg.Limits.MaxSidecar)))
	}
	return data, nil
}

// UpdateSidecar replaces a session's sidecar file with the result of fn, which
// receives the current content (nil when there is none). The read and the
// write happen under the store lock, so concurrent hook processes do not lose
// each other's changes. An error from fn leaves the file as it was. A file that
// cannot be read is an error and fn is not called, so damage is never
// silently overwritten.
func (s *Store) UpdateSidecar(session, suffix string, fn func(old []byte) ([]byte, error)) error {
	if err := s.checkSuffix(suffix); err != nil {
		return err
	}
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	path := s.sidecarPath(session, suffix)
	old, err := s.readSidecar(path)
	if err != nil {
		return err
	}
	data, err := fn(old)
	if err != nil {
		return err
	}
	if err := s.deps.FS.ReplaceFile(s.dir, s.cfg.Files.TmpPrefix, path, data); err != nil {
		return wrap("sidecar", err)
	}
	return nil
}
