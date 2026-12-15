package toolclass

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"time"

	"github.com/lukassto/zaslon/internal/migrate"
)

// FormatVersion is the on-disk version of the file ("v"). A newer file is
// refused and counts as absent until the binary is updated. A binary from
// before this file never reads it, so it keeps asking for the tool.
const FormatVersion = 1

const (
	fileMode = 0o600
	idLength = 8
)

// ErrCorrupt means the file exists but cannot be trusted. Readers treat it as
// "no classification", writers refuse to overwrite it.
var ErrCorrupt = errors.New("toolclass: corrupt tool classes file")

// ErrNotFound means no classification has the given id.
var ErrNotFound = errors.New("toolclass: no classification with that id")

// Evidence is what the suggestion showed when it was accepted.
type Evidence struct {
	Runs  int    `json:"runs"`
	Days  int    `json:"days"`
	First string `json:"first"`
	Last  string `json:"last"`
}

// Entry is the classification of one tool.
type Entry struct {
	ID    string `json:"id"`
	Tool  string `json:"tool"`
	Class string `json:"class"`
	// Created is UTC, RFC 3339.
	Created string `json:"created"`
	// Suggestion is the id of the learn suggestion it came from.
	Suggestion string    `json:"suggestion,omitempty"`
	Evidence   *Evidence `json:"evidence,omitempty"`
}

// FS is the file access the store needs.
type FS interface {
	ReadFile(name string) ([]byte, error)
	WriteFile(name string, data []byte, perm fs.FileMode) error
}

type file struct {
	Version int     `json:"v"`
	Classes []Entry `json:"classes"`
}

// Store is the file at one path.
type Store struct {
	fs   FS
	path string
	cfg  Config
}

// Open returns the store at path. Nothing is read until it is used.
func Open(fsys FS, path string, cfg Config) *Store { return &Store{fs: fsys, path: path, cfg: cfg} }

// List returns every classification. A missing file is an empty list.
func (s *Store) List() ([]Entry, error) {
	data, err := s.fs.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("toolclass: read: %w", err)
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil || f.Version < 1 {
		return nil, ErrCorrupt
	}
	if err := migrate.CheckKnown("tool classes", s.path, f.Version, FormatVersion); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	return f.Classes, nil
}

// Lookup returns the classification of a tool. A file that cannot be read is
// an error, and the caller keeps asking.
func (s *Store) Lookup(tool string) (Entry, bool, error) {
	list, err := s.List()
	if err != nil {
		return Entry{}, false, err
	}
	i := slices.IndexFunc(list, func(e Entry) bool { return e.Tool == tool })
	if i < 0 {
		return Entry{}, false, nil
	}
	return list[i], true, nil
}

// Add classifies a tool, replacing an earlier classification of it. The class
// must be one of the configuration.
func (s *Store) Add(tool, class, suggestion string, ev *Evidence, now time.Time) (Entry, error) {
	if _, ok := s.cfg.Classes[class]; !ok || tool == "" {
		return Entry{}, fmt.Errorf("toolclass: %q is not a class of tool %q", class, tool)
	}
	list, err := s.List()
	if err != nil {
		return Entry{}, err
	}
	list = slices.DeleteFunc(list, func(e Entry) bool { return e.Tool == tool })
	if len(list) >= s.cfg.MaxEntries {
		return Entry{}, fmt.Errorf("toolclass: %d classifications are stored, revoke some first", len(list))
	}
	e := Entry{Tool: tool, Class: class, Created: now.UTC().Format(time.RFC3339), Suggestion: suggestion, Evidence: ev}
	sum := sha256.Sum256([]byte(tool + "\x00" + class + "\x00" + e.Created))
	e.ID = hex.EncodeToString(sum[:])[:idLength]
	return e, s.save(append(list, e))
}

// Revoke removes one classification.
func (s *Store) Revoke(id string) error {
	list, err := s.List()
	if err != nil {
		return err
	}
	n := len(list)
	list = slices.DeleteFunc(list, func(e Entry) bool { return e.ID == id })
	if len(list) == n {
		return ErrNotFound
	}
	return s.save(list)
}

func (s *Store) save(list []Entry) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(file{Version: FormatVersion, Classes: list}); err != nil {
		return fmt.Errorf("toolclass: encode: %w", err)
	}
	if err := s.fs.WriteFile(s.path, buf.Bytes(), fileMode); err != nil {
		return fmt.Errorf("toolclass: write: %w", err)
	}
	return nil
}
