package policy

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/slashpath"
)

// scope limits a rule to the trees where it applies. It tests the working
// directory and the project directory of a call, each as written and with
// links resolved, so a link cannot move a call in or out of a tree unnoticed.
// Every doubt counts for the strict side: the rule applies.
type scope struct {
	in, out []string
}

// scopeOf builds the scope of the given lists, nil when both are empty. Every
// pattern is checked now, with a home directory that only serves the syntax
// check: the real home comes with each call.
func scopeOf(in, out []string) (*scope, error) {
	if len(in) == 0 && len(out) == 0 {
		return nil, nil
	}
	for _, list := range []struct {
		name string
		pats []string
	}{{"applies_in", in}, {"not_applies_in", out}} {
		for _, p := range list.pats {
			if err := checkScratchPlaceholder(p); err != nil {
				return nil, fmt.Errorf("%s %q: %w", list.name, p, err)
			}
			if _, err := slashpath.CompileGlob(strings.Replace(p, scratchPlaceholder, "/check/scratchpad", 1), "/home/check", false); err != nil {
				return nil, fmt.Errorf("%s %q: %w", list.name, p, err)
			}
		}
	}
	return &scope{in: in, out: out}, nil
}

// applies reports whether the rule exists for this call.
//
// With no known location the rule applies. With applies_in it applies when any
// known location is inside any listed tree. With not_applies_in it is left out
// only when every known location is inside an excluded tree, so an exclusion
// never hides a rule from a session that also works somewhere else.
//
// A command line that changes directory moves the call to places the session
// does not show. A literal directory counts as one more location, and a
// directory that cannot be resolved makes the location unknown: the rule
// applies, because a scope is no promise about a command that leaves it.
func (s *scope) applies(env *pathEnv) bool {
	if env.dirUnknown {
		return true
	}
	locs := s.locations(env)
	if len(locs) == 0 {
		return true
	}
	if len(s.in) > 0 && !s.anyInside(env, s.in, locs, true) {
		return false
	}
	return len(s.out) == 0 || !s.allInside(env, s.out, locs)
}

// locations lists the forms of the known working directories and the project
// directory: as written and with links resolved. A directory that is not
// absolute is unknown.
func (s *scope) locations(env *pathEnv) [][]string {
	var out [][]string
	for _, d := range slices.Concat(env.workDirs(), []string{env.project}) {
		if d == "" {
			continue
		}
		forms := env.variants(d)
		if len(forms) == 0 || !slashpath.Rooted(forms[0]) {
			continue
		}
		out = append(out, forms)
	}
	return out
}

// globs compiles the patterns for this call. A pattern that cannot be compiled
// for lack of a home is reported as unknown, never as a miss.
func (s *scope) globs(env *pathEnv, pats []string) (gs []slashpath.Glob, unknown bool) {
	for _, p := range pats {
		p, known := env.resolveScratchPlaceholder(p)
		if !known {
			unknown = true // no scratchpad is no answer: strict for applies_in, no exclusion for not_applies_in
			continue
		}
		g, err := slashpath.CompileGlob(foldWindowsPath(p), env.home, env.fold)
		if err != nil {
			if errors.Is(err, slashpath.ErrGlobNoHome) {
				unknown = true
			}
			continue
		}
		// Links in the fixed part of the pattern are resolved too, so a tree
		// that is reached through a link is the same tree.
		g = g.Rebase(env.resolve(g.Literal()))
		gs = append(gs, g)
	}
	return gs, unknown
}

// anyInside reports whether some form of some location lies in some glob. A
// pattern that cannot be compared makes the answer unknown, which is yes when
// the caller wants the strict side.
func (s *scope) anyInside(env *pathEnv, pats []string, locs [][]string, strict bool) bool {
	gs, unknown := s.globs(env, pats)
	if unknown && strict {
		return true
	}
	for _, forms := range locs {
		for _, f := range forms {
			for _, g := range gs {
				if g.Contains(f) {
					return true
				}
			}
		}
	}
	return false
}

// allInside reports whether every form of every location lies in some glob.
func (s *scope) allInside(env *pathEnv, pats []string, locs [][]string) bool {
	gs, _ := s.globs(env, pats)
	for _, forms := range locs {
		for _, f := range forms {
			inside := false
			for _, g := range gs {
				if g.Contains(f) {
					inside = true
					break
				}
			}
			if !inside {
				return false
			}
		}
	}
	return true
}

// scopedRule is a rule that exists only where its scopes and its agent gate
// apply. A rule of a file with a scope carries the scope of the file and its
// own.
type scopedRule struct {
	Rule
	scopes []*scope
	// agent limits the rule to an agent side or type, nil for no limit.
	agent *agentGate
}

// Evaluate implements [Rule].
func (r *scopedRule) Evaluate(u *unit) Outcome {
	if !r.applies(u) {
		return Outcome{}
	}
	return r.Rule.Evaluate(u)
}

func (r *scopedRule) applies(u *unit) bool {
	if r.agent != nil && !r.agent.applies(u.call) {
		return false
	}
	for _, s := range r.scopes {
		if !s.applies(u.env) {
			return false
		}
	}
	return true
}

// forExamples gives the rule without its scope: plain examples judge the shape
// of the command, the in_cwd examples judge the scope.
func (r *scopedRule) forExamples() Rule {
	if x, ok := r.Rule.(interface{ forExamples() Rule }); ok {
		return x.forExamples()
	}
	return r.Rule
}
