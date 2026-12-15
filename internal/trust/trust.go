// Package trust pins the SHA-256 of policy files outside the user's own
// policy.
//
// A project, or a directory above it, may carry its own policy file. Such a
// file is attacker reachable: the agent can write it. Only a person may declare
// one trusted, by running `zaslon trust PATH`, which records the hash of the
// file as it is now, under its own path. The engine then loads the file only
// while the pin of that path still matches its hash, so a later edit by the
// agent makes the file untrusted again instead of silently widening the
// policy, and a copy of a pinned file at another path is not trusted.
package trust

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"

	"github.com/lukassto/zaslon/internal/migrate"
)

// FormatVersion is the on-disk format version of the pin file, kept in its "v"
// field. The file has had version 1 from the start, so there is no older shape
// to migrate. A newer file is refused with a [migrate.NewerError] and every
// file counts as unpinned until the binary is updated. A change of the format
// needs a step in internal/migrate and a fixture in tests/upgrade.
const FormatVersion = 1

// pinFileMode keeps the pin file private to the user.
const pinFileMode = 0o600

// FS is the file access the store needs.
type FS interface {
	ReadFile(name string) ([]byte, error)
	WriteFile(name string, data []byte, perm fs.FileMode) error
}

// Status is how a file compares to its pin.
type Status int

// Statuses of a checked file.
const (
	// Unpinned means no pin exists for the file.
	Unpinned Status = iota
	// Pinned means the file has the pinned hash.
	Pinned
	// Changed means a pin exists and the file differs from it.
	Changed
)

// ErrCorrupt means the pin file exists but cannot be trusted. Callers treat
// every file as unpinned then, never as pinned.
var ErrCorrupt = errors.New("trust: corrupt pin file")

type pinFile struct {
	Version int               `json:"v"`
	Files   map[string]string `json:"files"`
}

// Store is the pin file at one path.
type Store struct {
	fs   FS
	path string
}

// Open returns the store at path. Nothing is read until it is used.
func Open(fsys FS, path string) *Store { return &Store{fs: fsys, path: path} }

// Hash returns the hex SHA-256 of data.
func Hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *Store) load() (pinFile, error) {
	data, err := s.fs.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return pinFile{Version: FormatVersion, Files: map[string]string{}}, nil
	}
	if err != nil {
		return pinFile{}, fmt.Errorf("trust: read pin file: %w", err)
	}
	var p pinFile
	if err := json.Unmarshal(data, &p); err != nil {
		return pinFile{}, ErrCorrupt
	}
	if err := migrate.CheckKnown("trust store", s.path, p.Version, FormatVersion); err != nil {
		return pinFile{}, fmt.Errorf("%w: %w", ErrCorrupt, err) // a file nobody can vouch for is corrupt for every caller
	}
	if p.Version != FormatVersion || p.Files == nil {
		return pinFile{}, ErrCorrupt
	}
	return p, nil
}

// Pin records the hash of data as the trusted content of file, which must be
// an absolute, cleaned path. It returns the pinned hash. A corrupt pin file is
// an error and is not overwritten, so damage is seen instead of hidden.
func (s *Store) Pin(file string, data []byte) (string, error) {
	p, err := s.load()
	if err != nil {
		return "", err
	}
	h := Hash(data)
	p.Files[file] = h
	out, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return "", fmt.Errorf("trust: encode pin file: %w", err)
	}
	if err := s.fs.WriteFile(s.path, append(out, '\n'), pinFileMode); err != nil {
		return "", fmt.Errorf("trust: write pin file: %w", err)
	}
	return h, nil
}

// Check compares data to the pin of file. On any error the status is Unpinned.
func (s *Store) Check(file string, data []byte) (Status, error) {
	p, err := s.load()
	if err != nil {
		return Unpinned, err
	}
	want, ok := p.Files[file]
	switch {
	case !ok:
		return Unpinned, nil
	case want == Hash(data):
		return Pinned, nil
	}
	return Changed, nil
}

// PinnedAt reports whether file is pinned with the given lower-case hex
// SHA-256. It makes a Store usable as the engine's trust store: a pin counts
// for the path it was made for only, so identical content at another path is
// not trusted. Any error, including a corrupt pin file, means "not pinned".
func (s *Store) PinnedAt(file, sha256Hex string) bool {
	p, err := s.load()
	if err != nil {
		return false
	}
	h, ok := p.Files[file]
	return ok && h == sha256Hex
}

// Pinned reports whether any file is pinned with the given lower-case hex
// SHA-256, whatever its path. The engine does not use it, it asks [PinnedAt].
// Any error, including a corrupt pin file, means "not pinned".
func (s *Store) Pinned(sha256Hex string) bool {
	p, err := s.load()
	if err != nil {
		return false
	}
	for _, h := range p.Files {
		if h == sha256Hex {
			return true
		}
	}
	return false
}
