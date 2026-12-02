package canary

import (
	"path/filepath"
	"sync"
)

// Snapshot is an immutable view of the registry at one moment. A hook process
// loads it once per call and asks it several questions.
type Snapshot struct {
	canaries []Canary
	entries  []entry
	cfg      Config
	resolver PathResolver

	once    sync.Once
	matcher *Matcher
}

// Load reads the registry. The snapshot is usable even when the error is not
// nil: it then holds the records that were valid, and the error says how many
// were not. Callers that fail closed should treat a non-nil error as a reason
// to ask.
func (s *Store) Load() (*Snapshot, error) {
	l, err := s.loadAll()
	if err != nil {
		return &Snapshot{cfg: s.cfg, resolver: s.deps.FS}, err
	}
	snap := &Snapshot{cfg: s.cfg, resolver: s.deps.FS}
	for _, r := range l.recs {
		snap.canaries = append(snap.canaries, r.canary())
		snap.entries = append(snap.entries, entry{canary: r.canary(), anchors: r.Anchors})
	}
	return snap, l.corruptError()
}

// Canaries returns the registered canaries, oldest first.
func (n *Snapshot) Canaries() []Canary { return append([]Canary(nil), n.canaries...) }

// Paths returns the decoy paths the policy should treat as read traps.
func (n *Snapshot) Paths() []string {
	out := make([]string, len(n.canaries))
	for i, c := range n.canaries {
		out[i] = c.Path
	}
	return out
}

// Matcher returns the matcher for all canaries, built once.
func (n *Snapshot) Matcher() *Matcher {
	n.once.Do(func() { n.matcher = newMatcher(n.entries, n.cfg) })
	return n.matcher
}

// Match finds decoy values in text, see [Matcher.Match].
func (n *Snapshot) Match(text string) []Hit { return n.Matcher().Match(text) }

// Check reports whether path is a decoy file. The path must be absolute. It is
// compared as given and after resolving symlinks, so a link to a decoy counts.
// A path that does not exist is compared by its resolved directory, because a
// decoy that was deleted is still a trap.
func (n *Snapshot) Check(path string) (Canary, bool) {
	if len(n.canaries) == 0 || !filepath.IsAbs(path) {
		return Canary{}, false
	}
	for _, candidate := range n.candidates(filepath.Clean(path)) {
		for _, c := range n.canaries {
			if samePath(c.Path, candidate, n.cfg.Paths.FoldCase) {
				return c, true
			}
		}
	}
	return Canary{}, false
}

// candidates are the spellings of a path worth comparing: as given, fully
// resolved, or with the directory resolved when the file itself is missing.
func (n *Snapshot) candidates(path string) []string {
	out := []string{path}
	if full, err := n.resolver.EvalSymlinks(path); err == nil {
		return append(out, full)
	}
	if dir, err := n.resolver.EvalSymlinks(filepath.Dir(path)); err == nil {
		out = append(out, filepath.Join(dir, filepath.Base(path)))
	}
	return out
}
