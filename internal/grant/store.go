package grant

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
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

// ErrAmbiguous means an id prefix names more than one grant.
var ErrAmbiguous = errors.New("grant: that id prefix names more than one grant")

// ErrForever means a grant that never ends cannot be extended.
var ErrForever = errors.New("grant: a forever grant has no end to extend")

// ErrExpired means a grant that ended cannot be extended: a new one is made.
var ErrExpired = errors.New("grant: the grant has ended")

// ErrAtLimit means the grant already ends as late as a lifetime may reach.
var ErrAtLimit = errors.New("grant: the grant already ends at the longest lifetime")

// legacyIDLength is the id length of files written before ids grew.
const legacyIDLength = 8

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
	if f.Version < 1 || len(f.Grants) > s.cfg.MaxActive+s.cfg.Retain.ExpiredMax {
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
	return s.soundPlace(g) && soundTimes(g) && soundBase(g) && idMatches(g, legacyIDLength)
}

// soundBase checks the mark of an extended grant: only a timed grant has one,
// and it is a time.
func soundBase(g Grant) bool {
	if g.Base == "" {
		return true
	}
	_, err := time.Parse(time.RFC3339, g.Base)
	return err == nil && !g.Forever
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
// Expired grants beyond the retention are removed on the way.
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
	list = s.retained(list, now)
	if countActive(list, now) >= s.cfg.MaxActive {
		return Grant{}, ErrFull
	}
	g.ID = makeID(g, s.cfg.IDLength)
	list = append(slices.DeleteFunc(list, func(x Grant) bool { return x.ID == g.ID }), g)
	return g, s.save(list)
}

// countActive counts the grants in force.
func countActive(list []Grant, now time.Time) int {
	n := 0
	for _, g := range list {
		if g.Active(now) {
			n++
		}
	}
	return n
}

// retained drops the expired grants that are too old or beyond the newest
// ExpiredMax, and keeps the order of the rest.
func (s *Store) retained(list []Grant, now time.Time) []Grant {
	var ended []Grant
	for _, g := range list {
		if !g.Active(now) {
			ended = append(ended, g)
		}
	}
	slices.SortFunc(ended, func(a, b Grant) int { return strings.Compare(b.Expires, a.Expires) })
	keep := map[string]bool{}
	for _, g := range ended {
		if t, ok := g.ExpiresAt(); ok && now.Sub(t) <= s.cfg.Retain.ExpiredFor && len(keep) < s.cfg.Retain.ExpiredMax {
			keep[g.ID] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(list), func(g Grant) bool { return !g.Active(now) && !keep[g.ID] })
}

// Resolve finds the grant an id names: the whole id, or a prefix of at least
// MinPrefix characters that no other grant shares.
func (s *Store) Resolve(list []Grant, id string) (int, error) {
	if i := slices.IndexFunc(list, func(g Grant) bool { return g.ID == id }); i >= 0 {
		return i, nil
	}
	if len(id) < s.cfg.MinPrefix {
		return -1, ErrNotFound
	}
	found := -1
	for i, g := range list {
		if strings.HasPrefix(g.ID, id) {
			if found >= 0 {
				return -1, ErrAmbiguous
			}
			found = i
		}
	}
	if found < 0 {
		return -1, ErrNotFound
	}
	return found, nil
}

// Revoke removes one grant, named by its id or a unique prefix of it.
func (s *Store) Revoke(id string) (Grant, error) {
	list, err := s.List()
	if err != nil {
		return Grant{}, err
	}
	i, err := s.Resolve(list, id)
	if err != nil {
		return Grant{}, err
	}
	g := list[i]
	return g, s.save(slices.Delete(list, i, i+1))
}

// Extend moves the end of a timed grant by add, counted from its current end
// and never past the longest lifetime counted from now. The id stays.
func (s *Store) Extend(id string, add time.Duration, now time.Time) (Grant, error) {
	if add <= 0 || add > s.cfg.Expiry.Max {
		return Grant{}, &ExpiryError{Min: time.Second, Max: s.cfg.Expiry.Max}
	}
	list, err := s.List()
	if err != nil {
		return Grant{}, err
	}
	i, err := s.Resolve(list, id)
	if err != nil {
		return Grant{}, err
	}
	g := list[i]
	next, err := s.extendedEnd(g, add, now)
	if err != nil {
		return Grant{}, err
	}
	if g.Base == "" {
		g.Base = g.Expires
	}
	g.Expires = next.UTC().Format(time.RFC3339)
	list[i] = g
	return g, s.save(list)
}

// Prune removes the expired grants beyond the retention and returns how many
// it removed.
func (s *Store) Prune(now time.Time) (int, error) {
	list, err := s.List()
	if err != nil {
		return 0, err
	}
	kept := s.retained(list, now)
	if len(kept) == len(list) {
		return 0, nil
	}
	return len(list) - len(kept), s.save(kept)
}

// extendedEnd is the new end of a grant: add after the current end, capped at
// the longest lifetime counted from now.
func (s *Store) extendedEnd(g Grant, add time.Duration, now time.Time) (time.Time, error) {
	end, ok := g.ExpiresAt()
	switch {
	case g.Forever:
		return time.Time{}, ErrForever
	case !ok || !g.Active(now):
		return time.Time{}, ErrExpired
	}
	next := end.Add(add)
	if limit := now.Add(s.cfg.Expiry.Max); next.After(limit) {
		next = limit
	}
	if !next.After(end) {
		return time.Time{}, ErrAtLimit
	}
	return next, nil
}
