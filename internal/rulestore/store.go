package rulestore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/semver"
)

// Files of the store, inside its directory.
const (
	currentFile  = "current.tar.gz"
	previousFile = "previous.tar.gz"
	stateFile    = "state.json"
	// DirName is the folder of the store inside the state directory.
	DirName = "rules"
	// privateMode keeps the files readable by the owner only.
	privateMode fs.FileMode = 0o600
)

// ErrDowngrade is returned when a bundle is not newer than the installed one.
var ErrDowngrade = errors.New("rules bundle is not newer than the installed one")

// ErrNothingToRollBack is returned when no previous bundle is kept.
var ErrNothingToRollBack = errors.New("there is no previous rules bundle")

// FS is the file access of the store. WriteFile must replace a file atomically.
type FS interface {
	ReadFile(name string) ([]byte, error)
	WriteFile(name string, data []byte, perm fs.FileMode) error
}

// State is the content of state.json. It records which archive is current, so
// a file swapped by hand or damaged on disk is noticed.
type State struct {
	Version     string    `json:"version"`
	SHA256      string    `json:"sha256"`
	InstalledAt time.Time `json:"installed_at"`
	// Previous names the kept archive. Empty when there is none.
	Previous       string `json:"previous,omitempty"`
	PreviousSHA256 string `json:"previous_sha256,omitempty"`
	// Available is a newer release found by `zaslon rules update --check`, with
	// the time of that check. The hook never writes it.
	Available string    `json:"available,omitempty"`
	CheckedAt time.Time `json:"checked_at,omitzero"`
}

// Store is the bundle store of one state directory.
type Store struct {
	FS FS
	// Dir is the folder of the store, normally <state dir>/rules.
	Dir string
	// Binary is the version of the running binary, checked against the manifest.
	Binary string
	Now    func() time.Time
}

// At returns the store of a state directory.
func At(fsys FS, stateDir, binary string, now func() time.Time) Store {
	return Store{FS: fsys, Dir: filepath.Join(stateDir, DirName), Binary: binary, Now: now}
}

func (s Store) path(name string) string { return filepath.Join(s.Dir, name) }

// State reads the state file. A missing file is no installed bundle and no
// error.
func (s Store) State() (State, bool, error) {
	raw, err := s.FS.ReadFile(s.path(stateFile))
	if errors.Is(err, fs.ErrNotExist) {
		return State{}, false, nil
	}
	if err != nil {
		return State{}, false, fmt.Errorf("rulestore: read state: %w", err)
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return State{}, false, fmt.Errorf("rulestore: state file is damaged: %w", err)
	}
	return st, true, nil
}

// Load returns the installed bundle, or nil when none is installed. Any
// problem with an installed bundle is an error, never a partial result.
func (s Store) Load() (*policy.Bundle, State, error) {
	st, ok, err := s.State()
	if err != nil || !ok || st.Version == "" {
		return nil, st, err
	}
	raw, err := s.FS.ReadFile(s.path(currentFile))
	if err != nil {
		return nil, st, fmt.Errorf("rulestore: read bundle: %w", err)
	}
	if hash(raw) != st.SHA256 {
		return nil, st, errors.New("rulestore: the installed bundle does not match its recorded hash")
	}
	b, err := policy.ReadBundle(raw, s.Binary)
	return b, st, err
}

func hash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// Install makes an archive the current bundle and keeps the one it replaces for
// rollback. The archive is read again, so only a bundle that fits this binary is
// stored, and it must be newer than the installed one.
func (s Store) Install(raw []byte) (State, error) {
	b, err := policy.ReadBundle(raw, s.Binary)
	if err != nil {
		return State{}, err
	}
	old, had, err := s.State()
	if err != nil {
		return State{}, err
	}
	if had && old.Version != "" {
		if err := newer(b.Version(), old.Version); err != nil {
			return State{}, err
		}
	}
	next := State{Version: b.Version(), SHA256: b.SHA256, InstalledAt: s.Now().UTC()}
	if had && old.Version != "" {
		if err := s.keepCurrent(); err != nil {
			return State{}, err
		}
		next.Previous, next.PreviousSHA256 = old.Version, old.SHA256
	}
	if err := s.FS.WriteFile(s.path(currentFile), raw, privateMode); err != nil {
		return State{}, fmt.Errorf("rulestore: write bundle: %w", err)
	}
	return next, s.writeState(next)
}

// keepCurrent copies the current archive to the previous slot.
func (s Store) keepCurrent() error {
	cur, err := s.FS.ReadFile(s.path(currentFile))
	if err != nil {
		return fmt.Errorf("rulestore: read bundle: %w", err)
	}
	if err := s.FS.WriteFile(s.path(previousFile), cur, privateMode); err != nil {
		return fmt.Errorf("rulestore: keep previous: %w", err)
	}
	return nil
}

func newer(have, installed string) error {
	a, err := semver.Parse(have)
	if err != nil {
		return fmt.Errorf("rulestore: %w", err)
	}
	b, err := semver.Parse(installed)
	if err != nil {
		return fmt.Errorf("rulestore: %w", err)
	}
	if a.Compare(b) <= 0 {
		return fmt.Errorf("%w: %s, installed %s", ErrDowngrade, have, installed)
	}
	return nil
}

// Rollback makes the previous bundle current again. The bundle it replaces
// becomes the previous one, so a second rollback undoes the first.
func (s Store) Rollback() (State, error) {
	st, ok, err := s.State()
	if err != nil {
		return State{}, err
	}
	if !ok || st.Previous == "" {
		return State{}, ErrNothingToRollBack
	}
	prev, err := s.FS.ReadFile(s.path(previousFile))
	if err != nil {
		return State{}, fmt.Errorf("rulestore: read previous: %w", err)
	}
	if hash(prev) != st.PreviousSHA256 {
		return State{}, errors.New("rulestore: the previous bundle does not match its recorded hash")
	}
	if _, err := policy.ReadBundle(prev, s.Binary); err != nil {
		return State{}, err
	}
	if err := s.keepCurrent(); err != nil {
		return State{}, err
	}
	if err := s.FS.WriteFile(s.path(currentFile), prev, privateMode); err != nil {
		return State{}, fmt.Errorf("rulestore: write bundle: %w", err)
	}
	next := State{
		Version: st.Previous, SHA256: st.PreviousSHA256, InstalledAt: s.Now().UTC(),
		Previous: st.Version, PreviousSHA256: st.SHA256, Available: st.Available, CheckedAt: st.CheckedAt,
	}
	return next, s.writeState(next)
}

// NoteAvailable records the newer release found by a check, with the time of
// the check. An empty version records that nothing newer exists.
func (s Store) NoteAvailable(version string) error {
	st, _, err := s.State()
	if err != nil {
		return err
	}
	st.Available, st.CheckedAt = version, s.Now().UTC()
	return s.writeState(st)
}

func (s Store) writeState(st State) error {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("rulestore: encode state: %w", err)
	}
	if err := s.FS.WriteFile(s.path(stateFile), append(raw, '\n'), privateMode); err != nil {
		return fmt.Errorf("rulestore: write state: %w", err)
	}
	return nil
}

// Previous returns the kept previous bundle, or nil when there is none.
func (s Store) Previous() (*policy.Bundle, error) {
	st, ok, err := s.State()
	if err != nil || !ok || st.Previous == "" {
		return nil, err
	}
	raw, err := s.FS.ReadFile(s.path(previousFile))
	if err != nil {
		return nil, fmt.Errorf("rulestore: read previous: %w", err)
	}
	if hash(raw) != st.PreviousSHA256 {
		return nil, errors.New("rulestore: the previous bundle does not match its recorded hash")
	}
	return policy.ReadBundle(raw, s.Binary)
}

// Clear makes the built-in rules the only rules again. The archives stay on
// disk but are no longer recorded, so nothing loads them.
func (s Store) Clear() error {
	st, _, err := s.State()
	if err != nil {
		return err
	}
	return s.writeState(State{Available: st.Available, CheckedAt: st.CheckedAt})
}
