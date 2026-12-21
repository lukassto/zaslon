package grant

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"time"

	"github.com/lukassto/zaslon/internal/migrate"
	"github.com/lukassto/zaslon/internal/slashpath"
)

// FormatVersion is the newest on-disk version of the grants file ("v") this
// binary reads and writes. A newer file is refused, and every grant counts as
// absent until the binary is updated.
const FormatVersion = 1

const fileMode = 0o600

// ErrCorrupt means the file exists but cannot be trusted: it does not parse, it
// has a field this build does not know, or a grant does not match its id.
// Readers treat it as "no grants", writers refuse to overwrite it.
var ErrCorrupt = errors.New("grant: corrupt grants file")

// ErrNotFound means no grant has the given id.
var ErrNotFound = errors.New("grant: no grant with that id")

// ErrFull means the file holds as many grants as the limit allows.
var ErrFull = errors.New("grant: too many grants are stored, revoke some first")

// FS is the file access the store needs.
type FS interface {
	ReadFile(name string) ([]byte, error)
	WriteFile(name string, data []byte, perm fs.FileMode) error
}

type file struct {
	Version int     `json:"v"`
	Grants  []Grant `json:"grants"`
}

// Store is the grants file at one path.
type Store struct {
	fs   FS
	path string
	cfg  Config
}

// Open returns the store at path. Nothing is read until it is used.
func Open(fsys FS, path string, cfg Config) *Store { return &Store{fs: fsys, path: path, cfg: cfg} }

// List returns every grant in the file, expired ones included. A missing file
// is an empty list. Any problem with the file is [ErrCorrupt] and no grant.
func (s *Store) List() ([]Grant, error) {
	data, err := s.fs.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("grant: read: %w", err)
	}
	var f file
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil || dec.More() {
		return nil, ErrCorrupt
	}
	if err := migrate.CheckKnown("grants", s.path, f.Version, FormatVersion); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	if f.Version < 1 || len(f.Grants) > s.cfg.MaxActive {
		return nil, ErrCorrupt
	}
	for _, g := range f.Grants {
		if !s.sound(g) {
			return nil, ErrCorrupt
		}
	}
	return f.Grants, nil
}

// sound says that a grant is well formed and matches its id.
func (s *Store) sound(g Grant) bool {
	return s.soundPlace(g) && soundTimes(g) && g.ID != "" && g.ID == makeID(g, s.cfg.IDLength)
}

// soundPlace checks the scope, the globs and the rules. A glob must already be
// in its clean form: the file is written by this build, so anything else was
// edited.
func (s *Store) soundPlace(g Grant) bool {
	if len(g.Rules) == 0 || !slashpath.Rooted(g.Scope.Dir) || (g.Scope.Real != "" && !slashpath.Rooted(g.Scope.Real)) {
		return false
	}
	if _, err := s.cfg.CheckGlobs(g.Globs, false); err != nil {
		return false
	}
	for _, glob := range g.Globs {
		if clean, err := s.cfg.checkGlob(glob); err != nil || clean != glob {
			return false
		}
	}
	return true
}

// soundTimes checks that a grant has a creation time and either an expiry or
// the forever mark, never both and never neither.
func soundTimes(g Grant) bool {
	if _, err := time.Parse(time.RFC3339, g.Created); err != nil || g.Forever != (g.Expires == "") {
		return false
	}
	_, ok := g.ExpiresAt()
	return g.Forever || ok
}

func (s *Store) save(list []Grant) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if list == nil {
		list = []Grant{}
	}
	if err := enc.Encode(file{Version: FormatVersion, Grants: list}); err != nil {
		return fmt.Errorf("grant: encode: %w", err)
	}
	if err := s.fs.WriteFile(s.path, buf.Bytes(), fileMode); err != nil {
		return fmt.Errorf("grant: write: %w", err)
	}
	return nil
}

// New is what a person asks for. The scope and the globs are checked by the
// caller with [Config.ResolveScope] and [Config.CheckGlobs], Add checks them
// again so that no caller can store what the engine would not honour.
type New struct {
	Scope Scope
	Globs []string
	// TTL is the lifetime, zero for the default. It is ignored with Forever.
	TTL     time.Duration
	Forever bool
}

// Add stores a new grant. It relaxes every rule that the configuration lists.
// Expired grants are removed on the way, so they never fill the file.
func (s *Store) Add(n New, now time.Time) (Grant, error) {
	globs, err := s.cfg.CheckGlobs(n.Globs, false)
	if err != nil {
		return Grant{}, err
	}
	if !slashpath.Rooted(n.Scope.Dir) {
		return Grant{}, &ScopeError{Reason: ScopeRelative, Path: n.Scope.Dir}
	}
	g := Grant{Scope: n.Scope, Globs: globs, Rules: s.cfg.RuleIDs(), Created: now.UTC().Format(time.RFC3339), Forever: n.Forever}
	if !n.Forever {
		ttl, err := s.cfg.ClampExpiry(n.TTL)
		if err != nil {
			return Grant{}, err
		}
		g.Expires = now.UTC().Add(ttl).Format(time.RFC3339)
	}
	list, err := s.List()
	if err != nil {
		return Grant{}, err
	}
	list = slices.DeleteFunc(list, func(x Grant) bool { return !x.Active(now) })
	if len(list) >= s.cfg.MaxActive {
		return Grant{}, ErrFull
	}
	g.ID = makeID(g, s.cfg.IDLength)
	list = append(slices.DeleteFunc(list, func(x Grant) bool { return x.ID == g.ID }), g)
	return g, s.save(list)
}

// Revoke removes one grant.
func (s *Store) Revoke(id string) (Grant, error) {
	list, err := s.List()
	if err != nil {
		return Grant{}, err
	}
	i := slices.IndexFunc(list, func(g Grant) bool { return g.ID == id })
	if i < 0 {
		return Grant{}, ErrNotFound
	}
	g := list[i]
	return g, s.save(slices.Delete(list, i, i+1))
}

// Prune removes the expired grants and returns how many it removed.
func (s *Store) Prune(now time.Time) (int, error) {
	list, err := s.List()
	if err != nil {
		return 0, err
	}
	n := len(list)
	list = slices.DeleteFunc(list, func(g Grant) bool { return !g.Active(now) })
	if len(list) == n {
		return 0, nil
	}
	return n - len(list), s.save(list)
}
