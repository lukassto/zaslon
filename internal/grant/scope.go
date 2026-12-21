package grant

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/slashpath"
)

// Reasons of a [ScopeError].
const (
	ScopeEmpty     = "empty"
	ScopeRelative  = "relative"
	ScopeEscape    = "escape"
	ScopeMissing   = "missing"
	ScopeRoot      = "root"
	ScopeHome      = "home"
	ScopeProtected = "protected"
)

// ScopeError says why a directory cannot be the scope of a grant.
type ScopeError struct {
	Reason string
	Path   string
}

func (e *ScopeError) Error() string {
	return fmt.Sprintf("grant: the scope %q is refused: %s", e.Path, e.Reason)
}

// ScopeEnv is what the scope check asks of the outside world.
type ScopeEnv struct {
	// Home is the home directory of the person.
	Home string
	// EvalLinks resolves symbolic links. Nil takes a path as written.
	EvalLinks func(string) (string, error)
	// IsDir says whether a path is an existing directory.
	IsDir func(string) bool
	// Protected are paths of this installation that no scope may touch: the
	// configuration, the state, the binary. They join [Config.ProtectedPaths].
	Protected []string
}

// ResolveScope turns what the person typed into a [Scope], or refuses it. The
// directory must exist and be absolute, a leading "~" stands for the home
// directory, and a ".." segment is refused instead of resolved, so a scope
// never reaches somewhere the person did not name. The root, the home
// directory, a parent of the home directory and every directory that is, holds
// or lies inside a protected path are refused, so the guard's own files can
// never be granted away.
func (c Config) ResolveScope(raw string, env ScopeEnv) (Scope, error) {
	if strings.TrimSpace(raw) == "" {
		return Scope{}, &ScopeError{Reason: ScopeEmpty, Path: raw}
	}
	if slices.Contains(strings.Split(strings.ReplaceAll(raw, `\`, "/"), "/"), "..") {
		return Scope{}, &ScopeError{Reason: ScopeEscape, Path: raw}
	}
	dir, _ := slashpath.Resolve(raw, "", env.Home)
	if !slashpath.Rooted(dir) {
		return Scope{}, &ScopeError{Reason: ScopeRelative, Path: raw}
	}
	if env.IsDir == nil || !env.IsDir(dir) {
		return Scope{}, &ScopeError{Reason: ScopeMissing, Path: dir}
	}
	resolved, err := resolveLinks(dir, env)
	if err != nil {
		return Scope{}, err
	}
	for _, d := range []string{dir, resolved} {
		if err := c.refuseScope(d, env); err != nil {
			return Scope{}, err
		}
	}
	s := Scope{Dir: dir}
	if resolved != dir {
		s.Real = resolved
	}
	return s, nil
}

// resolveLinks follows the links of a scope. A path that cannot be resolved is
// not an existing directory.
func resolveLinks(dir string, env ScopeEnv) (string, error) {
	if env.EvalLinks == nil {
		return dir, nil
	}
	r, err := env.EvalLinks(dir)
	if err != nil {
		return "", &ScopeError{Reason: ScopeMissing, Path: dir}
	}
	r, _ = slashpath.Resolve(r, "", "")
	return r, nil
}

// refuseScope checks one form of a scope against the places it may never reach.
func (c Config) refuseScope(dir string, env ScopeEnv) error {
	if dir == "/" || path.Clean(dir) == "." {
		return &ScopeError{Reason: ScopeRoot, Path: dir}
	}
	if env.Home != "" {
		h, _ := slashpath.Resolve(env.Home, "", "")
		if slashpath.Inside(h, dir) {
			return &ScopeError{Reason: ScopeHome, Path: dir}
		}
	}
	for _, p := range c.protectedList(env) {
		if slashpath.Inside(p, dir) || slashpath.Inside(dir, p) {
			return &ScopeError{Reason: ScopeProtected, Path: dir}
		}
	}
	return nil
}

// protectedList is the protected paths, with ~ expanded and with and without
// links resolved.
func (c Config) protectedList(env ScopeEnv) []string {
	var out []string
	for _, p := range append(append([]string(nil), c.ProtectedPaths...), env.Protected...) {
		abs, _ := slashpath.Resolve(strings.TrimSuffix(p, "/**"), "", env.Home)
		if !slashpath.Rooted(abs) {
			continue
		}
		out = append(out, abs)
		if env.EvalLinks != nil {
			if r, err := env.EvalLinks(abs); err == nil && r != abs {
				r, _ = slashpath.Resolve(r, "", "")
				out = append(out, r)
			}
		}
	}
	return out
}
