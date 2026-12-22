package taint

import (
	"slices"
	"strings"
)

// AmbiguousError is returned by [Store.Resolve] when a prefix fits several
// sessions. It carries their file ids, so a caller can list them. It satisfies
// errors.Is(err, ErrAmbiguousSession).
type AmbiguousError struct {
	// IDs are the file ids that fit, newest first.
	IDs []string
}

func (e *AmbiguousError) Error() string { return ErrAmbiguousSession.Error() }

// Unwrap makes errors.Is(err, ErrAmbiguousSession) hold.
func (e *AmbiguousError) Unwrap() error { return ErrAmbiguousSession }

// MinPrefix is the shortest id prefix a person may type in the terminal.
func (s *Store) MinPrefix() int { return s.cfg.List.MinPrefix }

// Resolve returns the file id of the one session whose file id starts with
// ref. A ref shorter than minLen or not hexadecimal fails with a bad id, no
// match with [ErrNoSession], and several matches with an [*AmbiguousError].
func (s *Store) Resolve(ref string, minLen int) (string, error) {
	ref = strings.ToLower(ref)
	if len(ref) < minLen || !isHex(ref) {
		return "", fail("bad_session_id")
	}
	entries, err := s.List()
	if err != nil {
		return "", err
	}
	var ids []string
	for _, e := range entries {
		if strings.HasPrefix(e.ID, ref) {
			ids = append(ids, e.ID)
		}
	}
	switch len(ids) {
	case 0:
		return "", ErrNoSession
	case 1:
		return ids[0], nil
	}
	return "", &AmbiguousError{IDs: slices.Clone(ids)}
}
