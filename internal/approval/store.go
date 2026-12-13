package approval

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"time"

	"github.com/lukassto/zaslon/internal/migrate"
)

// FormatVersion is the newest on-disk version of the approvals file ("v") this
// binary reads and writes. A newer file is refused, and every approval counts
// as absent until the binary is updated. A change of the format needs a step
// in internal/migrate.
//
// Version 1 is what 0.1.x wrote. Version 2 adds the scoped release
// ([KindRelease]). The file is written as version 2 only while it holds a
// release, and as version 1 otherwise, so a file without a release stays
// byte-compatible with 0.1.x. A 0.1.x binary refuses a version 2 file, which
// is the strict side: it can never read a release as a broader approval.
//
// Version 3 adds [Suspension] and is written only while an approval is
// suspended. A binary that does not know the field would honour the approval
// again, so it must refuse the file too: every approval counts as absent for
// it, which is the strict side.
const FormatVersion = 3

// versionFor is the lowest version that can hold the approvals.
func versionFor(list []Approval) int {
	if slices.ContainsFunc(list, func(a Approval) bool { return a.Suspended != nil }) {
		return 3
	}
	for _, a := range list {
		if a.Kind == KindRelease || a.Release != nil {
			return 2
		}
	}
	return 1
}

const fileMode = 0o600

// ErrCorrupt means the file exists but cannot be trusted. Readers treat it as
// "no approvals", writers refuse to overwrite it.
var ErrCorrupt = errors.New("approval: corrupt approvals file")

// ErrLearnedExtend means a learned approval cannot be extended: its evidence
// is a point in time, a new suggestion replaces it.
var ErrLearnedExtend = errors.New("approval: a learned approval cannot be extended, accept a new suggestion")

// ErrNotFound means no approval has the given id.
var ErrNotFound = errors.New("approval: no approval with that id")

// FS is the file access the store needs.
type FS interface {
	ReadFile(name string) ([]byte, error)
	WriteFile(name string, data []byte, perm fs.FileMode) error
}

type file struct {
	Version   int        `json:"v"`
	Approvals []Approval `json:"approvals"`
}

// Store is the approvals file at one path.
type Store struct {
	fs   FS
	path string
	cfg  Config
}

// Open returns the store at path. Nothing is read until it is used.
func Open(fsys FS, path string, cfg Config) *Store { return &Store{fs: fsys, path: path, cfg: cfg} }

// List returns every approval in the file, expired ones included. A missing
// file is an empty list.
func (s *Store) List() ([]Approval, error) {
	data, err := s.fs.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("approval: read: %w", err)
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, ErrCorrupt
	}
	if err := migrate.CheckKnown("approvals", s.path, f.Version, FormatVersion); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	if f.Version < 1 {
		return nil, ErrCorrupt
	}
	return f.Approvals, nil
}

func (s *Store) save(list []Approval) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // shapes hold "<arg>", which a person reads in this file
	enc.SetIndent("", "  ")
	if err := enc.Encode(file{Version: versionFor(list), Approvals: list}); err != nil {
		return fmt.Errorf("approval: encode: %w", err)
	}
	if err := s.fs.WriteFile(s.path, buf.Bytes(), fileMode); err != nil {
		return fmt.Errorf("approval: write: %w", err)
	}
	return nil
}

// NewApproval is what a person asks for.
type NewApproval struct {
	Scope   Scope
	Shape   string
	Project Project
	TTL     time.Duration
}

// Add stores a new approval. It checks eligibility, the shape, the project and
// the expiry bounds, so no caller can create an approval the engine would
// refuse to honour.
func (s *Store) Add(n NewApproval, now time.Time) (Approval, error) {
	ttl, err := s.cfg.ClampExpiry(n.TTL)
	if err != nil {
		return Approval{}, err
	}
	return s.add(n, ttl, Approval{}, now)
}

// Learned is what a learned approval records besides the usual fields.
type Learned struct {
	// Suggestion is the learn suggestion id.
	Suggestion string
	// Basis names the rules in force, see [Query.Basis]. It must not be empty.
	Basis    string
	Evidence Evidence
}

// AddLearned stores an approval of kind [KindLearned]. The lifetime is checked
// against the learned bounds, and every other check of [Store.Add] applies.
func (s *Store) AddLearned(n NewApproval, l Learned, now time.Time) (Approval, error) {
	if l.Suggestion == "" || l.Basis == "" {
		return Approval{}, errors.New("approval: a learned approval needs a suggestion id and a rules basis")
	}
	ttl, err := s.cfg.ClampLearned(n.TTL)
	if err != nil {
		return Approval{}, err
	}
	ev := l.Evidence
	return s.add(n, ttl, Approval{Kind: KindLearned, Basis: l.Basis, Suggestion: l.Suggestion, Evidence: &ev}, now)
}

// add checks and stores one approval. base carries the fields of its kind.
func (s *Store) add(n NewApproval, ttl time.Duration, base Approval, now time.Time) (Approval, error) {
	if err := s.check(n); err != nil {
		return Approval{}, err
	}
	list, err := s.List()
	if err != nil {
		return Approval{}, err
	}
	if len(list) >= s.cfg.MaxActive {
		return Approval{}, fmt.Errorf("approval: %d approvals are stored, prune or revoke some first", len(list))
	}
	a := base
	a.Scope, a.Shape, a.Project = n.Scope, n.Shape, n.Project
	a.Created, a.Expires = now.UTC().Format(time.RFC3339), now.UTC().Add(ttl).Format(time.RFC3339)
	a.ID = makeID(a, s.cfg.IDLength)
	return a, s.save(replaceByID(list, a))
}

func (s *Store) check(n NewApproval) error {
	switch {
	case n.Shape == "":
		return errors.New("approval: a shape is required")
	case n.Project.Path == "" && n.Project.Remote == "":
		return errors.New("approval: a project is required")
	case n.Scope.Kind != KindRule && n.Scope.Kind != KindPack, n.Scope.Value == "":
		return errors.New("approval: a rule id or a pack is required")
	}
	probe := n.Scope.Value
	if n.Scope.Kind == KindPack {
		probe += s.cfg.PackSeparator + "x"
	}
	if !s.cfg.Eligible(probe) {
		return fmt.Errorf("approval: %q cannot be approved, it is a guard rule", n.Scope.Value)
	}
	return nil
}

// Extend sets a new expiry of an approval, counted from now.
func (s *Store) Extend(id string, ttl time.Duration, now time.Time) (Approval, error) {
	ttl, err := s.cfg.ClampExpiry(ttl)
	if err != nil {
		return Approval{}, err
	}
	list, err := s.List()
	if err != nil {
		return Approval{}, err
	}
	i := slices.IndexFunc(list, func(a Approval) bool { return a.ID == id })
	if i < 0 {
		return Approval{}, ErrNotFound
	}
	if list[i].Kind == KindLearned {
		return Approval{}, ErrLearnedExtend
	}
	if list[i].Kind == KindRelease {
		return Approval{}, ErrReleaseExtend
	}
	list[i].Expires = now.UTC().Add(ttl).Format(time.RFC3339)
	return list[i], s.save(list)
}

// Revoke removes one approval.
func (s *Store) Revoke(id string) error {
	list, err := s.List()
	if err != nil {
		return err
	}
	n := len(list)
	list = slices.DeleteFunc(list, func(a Approval) bool { return a.ID == id })
	if len(list) == n {
		return ErrNotFound
	}
	return s.save(list)
}

// Suspend marks an approval as suspended. An approval already suspended keeps
// its first reason.
func (s *Store) Suspend(id string, sus Suspension) error {
	list, err := s.List()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(a Approval) bool { return a.ID == id })
	if i < 0 {
		return ErrNotFound
	}
	if list[i].Suspended != nil {
		return nil
	}
	list[i].Suspended = &sus
	return s.save(list)
}

// Prune removes the expired approvals and returns how many it removed.
func (s *Store) Prune(now time.Time) (int, error) {
	list, err := s.List()
	if err != nil {
		return 0, err
	}
	n := len(list)
	list = slices.DeleteFunc(list, func(a Approval) bool { return !a.Active(now) })
	if len(list) == n {
		return 0, nil
	}
	return n - len(list), s.save(list)
}

// Count renders n for messages.
func Count(n int) string { return itoa(n) }

// replaceByID returns list with a in place of any approval of the same id,
// appended at the end.
func replaceByID(list []Approval, a Approval) []Approval {
	return append(slices.DeleteFunc(list, func(o Approval) bool { return o.ID == a.ID }), a)
}
