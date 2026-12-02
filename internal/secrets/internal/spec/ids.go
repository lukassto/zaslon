package spec

import (
	"errors"
	"fmt"
	"strings"
)

// maxIDLen bounds a rule id, which ends up inside every placeholder.
const maxIDLen = 64

// ValidID reports whether id is a well-formed rule id: lower case ASCII letters
// and digits in dash separated segments, at most 64 bytes. The shape keeps ids
// safe inside the bracketed placeholder and stable across tools.
func ValidID(id string) bool {
	if id == "" || len(id) > maxIDLen || id[0] == '-' || id[len(id)-1] == '-' || strings.Contains(id, "--") {
		return false
	}
	for i := 0; i < len(id); i++ {
		if !idByte(id[i]) {
			return false
		}
	}
	return true
}

func idByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-'
}

// idSet checks that ids are well formed and unique inside one namespace.
type idSet struct {
	namespace string
	seen      map[string]struct{}
}

func newIDSet(namespace string) *idSet {
	return &idSet{namespace: namespace, seen: make(map[string]struct{})}
}

func (s *idSet) add(id string) error {
	if !ValidID(id) {
		return fmt.Errorf("%s id %q is not lower case kebab case of at most %d bytes", s.namespace, id, maxIDLen)
	}
	if _, dup := s.seen[id]; dup {
		return fmt.Errorf("duplicate %s id %q", s.namespace, id)
	}
	s.seen[id] = struct{}{}
	return nil
}

func (s *idSet) has(id string) bool {
	_, ok := s.seen[id]
	return ok
}

// joinProblems returns nil for no problems and one joined error otherwise.
func joinProblems(problems []error) error {
	return errors.Join(problems...)
}
