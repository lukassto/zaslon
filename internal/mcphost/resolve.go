package mcphost

import (
	"slices"
	"strings"
)

// Set is every definition found for one project, with the information that
// decides which of them the host starts.
type Set struct {
	defs    []Definition
	managed bool
}

// NewSet collects definitions of all scopes. managedPresent says that a
// managed file exists: the host then starts only the servers of that file, so
// a definition of any other scope is never the one that runs.
func NewSet(defs []Definition, managedPresent bool) Set {
	return Set{defs: slices.Clone(defs), managed: managedPresent}
}

// Resolution is the definition that runs for a server name, and the ones it
// hides.
type Resolution struct {
	Effective Definition
	Shadowed  []Definition
}

// precedence lists the scopes from the one that wins. With a managed file the
// managed scope is the only one.
func (s Set) precedence() []Scope {
	if s.managed {
		return []Scope{ScopeManaged}
	}
	return []Scope{ScopeLocal, ScopeProject, ScopeUser}
}

// Resolve finds the definition behind the server part of a tool name. The
// scopes are tried local, project, user, and the first one that has the name
// wins. Two names of that scope that the host turns into the same server part
// are ambiguous, and so is no answer at all. A tool name is split at the first
// double underscore, so a definition named "a__b" cannot be told from a tool
// "b" of the server "a": when any definition has a name that starts with
// server plus a double underscore, the answer is ambiguous too, whatever
// scope it is in.
func (s Set) Resolve(server string) (Resolution, error) {
	if s.hasDoubleUnderscoreExtension(server) {
		return Resolution{}, ErrAmbiguous
	}
	var res Resolution
	found := false
	for _, scope := range s.precedence() {
		matches := s.named(scope, server)
		if len(matches) == 0 {
			continue
		}
		if found {
			res.Shadowed = append(res.Shadowed, matches...)
			continue
		}
		if !sameName(matches) {
			return Resolution{}, ErrAmbiguous
		}
		res.Effective, found = matches[len(matches)-1], true
	}
	res.Shadowed = append(res.Shadowed, s.outsidePrecedence(server)...)
	if !found {
		return Resolution{}, ErrNotFound
	}
	return res, nil
}

func (s Set) hasDoubleUnderscoreExtension(server string) bool {
	return slices.ContainsFunc(s.defs, func(d Definition) bool { return strings.HasPrefix(NormalizeName(d.Name), server+"__") })
}

// outsidePrecedence returns the definitions of the name that sit in a scope the
// host does not start from, which is every other scope when a managed file exists.
func (s Set) outsidePrecedence(server string) []Definition {
	var out []Definition
	for _, d := range s.defs {
		if NormalizeName(d.Name) == server && !slices.Contains(s.precedence(), d.Scope) {
			out = append(out, d)
		}
	}
	return out
}

func (s Set) named(scope Scope, server string) []Definition {
	var out []Definition
	for _, d := range s.defs {
		if d.Scope == scope && NormalizeName(d.Name) == server {
			out = append(out, d)
		}
	}
	return out
}

func sameName(defs []Definition) bool {
	return !slices.ContainsFunc(defs, func(d Definition) bool { return d.Name != defs[0].Name })
}

// Effective returns the definition that runs for each server name, ordered by
// name. An ambiguous name is left out.
func (s Set) Effective() []Definition {
	seen := map[string]bool{}
	var names []string
	for _, d := range s.defs {
		if n := NormalizeName(d.Name); !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	slices.Sort(names)
	var out []Definition
	for _, n := range names {
		if r, err := s.Resolve(n); err == nil {
			out = append(out, r.Effective)
		}
	}
	return out
}
