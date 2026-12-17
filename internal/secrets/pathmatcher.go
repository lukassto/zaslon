package secrets

import (
	"fmt"
	"strings"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// pathMatcher answers CredentialPath from the catalogue of paths.yml. It is
// read-only after construction and safe for concurrent use.
type pathMatcher struct {
	p      spec.Paths
	rules  []credentialRule
	fsys   FileSystem
	lookup func(string) (string, bool)
	fold   bool
}

// credentialRule is one catalogue entry with its compiled patterns.
type credentialRule struct {
	id, category, why string
	low               bool
	patterns          []pathPattern
	except            []pathPattern
}

func (r *Redactor) buildPaths() (*pathMatcher, error) {
	p, err := spec.LoadPaths(r.data)
	if err != nil {
		return nil, fmt.Errorf("secrets: %w", err)
	}
	r.override.applyPaths(&p)
	m := &pathMatcher{p: p, fsys: r.fsys, lookup: r.lookup, fold: contains(p.CaseInsensitivePlatform, r.platform)}
	for _, e := range p.Entries {
		cr := credentialRule{id: e.ID, category: e.Category, why: e.Why, low: e.Low}
		for _, pat := range e.Patterns {
			cr.patterns = append(cr.patterns, compilePathPattern(pat))
		}
		for _, pat := range e.Except {
			cr.except = append(cr.except, compilePathPattern(pat))
		}
		m.rules = append(m.rules, cr)
	}
	return m, nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// CredentialPath reports whether reading p touches a credential store.
//
// It expands ~, $HOME, %USERPROFILE%, XDG variables and a few well-known
// credential environment variables at the start of p, normalises ./ and ../
// lexically, and resolves symlinks when the path (or its longest existing
// prefix) exists. If resolution fails it falls back to the lexical path, never
// to "no match". Matching is case-insensitive on macOS and Windows, where the
// file system is. A relative path is matched both below the working directory
// and as a path of unknown location, so ../.aws/credentials is caught.
//
// Glob characters are handled as patterns: a path like ~/.a*/credentials
// matches when the glob could expand to a catalogue entry, and the rule id then
// carries the suffix "-glob". A path outside the home directory, such as
// /home/other/.ssh/id_rsa matches as well, because another user's credentials
// are credentials. When the catalogue cannot be loaded the answer is a match.
func (r *Redactor) CredentialPath(p, home string) (PathMatch, bool) {
	m, err := r.paths.get(r.buildPaths)
	if err != nil {
		return r.unavailable(), true
	}
	return m.match(p, home)
}

func (r *Redactor) unavailable() PathMatch {
	v := r.limits.Unavailable
	return PathMatch{Rule: v.Rule, Category: v.Category, Why: v.Why}
}

// match is CredentialPath on a loaded catalogue.
func (m *pathMatcher) match(p, home string) (PathMatch, bool) {
	if p == "" {
		return PathMatch{}, false
	}
	if len(p) > m.p.MaxPathLen {
		// An overlong path cannot be a real file name, and analysing it would
		// cost time for nothing, so it is treated as a match (fail safe).
		v := m.p.TooLong
		return PathMatch{Rule: v.Rule, Category: v.Category, Why: v.Why}, true
	}
	home = m.homeOrLookup(home)
	best := PathMatch{}
	found := false
	for _, alt := range m.expandBraces(p) {
		var done bool
		best, found, done = m.matchAlternative(alt, home, best, found)
		if done {
			return best, true
		}
	}
	return best, found
}

// matchAlternative folds the readings of one brace alternative into the best
// match so far. A strong match ends the search, a weak one is kept in case
// nothing better turns up.
func (m *pathMatcher) matchAlternative(alt, home string, best PathMatch, found bool) (PathMatch, bool, bool) {
	for _, c := range m.candidates(alt, home) {
		hit, ok := m.matchCandidate(c)
		if !ok {
			continue
		}
		if !found || weaker(best) > weaker(hit) {
			best, found = hit, true
		}
		if !best.Low && !best.Ambiguous {
			return best, true, true
		}
	}
	return best, found, false
}

// weaker ranks a match by how little it asks of the caller: 0 for a firm hit,
// 1 for an ambiguous glob, 2 for weak evidence.
func weaker(m PathMatch) int {
	switch {
	case m.Low:
		return 2
	case m.Ambiguous:
		return 1
	}
	return 0
}

// homeOrLookup returns home, or the first home variable the injected lookup
// knows when the caller gave none.
func (m *pathMatcher) homeOrLookup(home string) string {
	if home != "" || m.lookup == nil {
		return home
	}
	for _, name := range m.p.HomeVars {
		if v, ok := m.lookup(name); ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	return home
}
