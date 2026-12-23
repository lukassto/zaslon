package policy

import (
	"slices"
	"strings"
)

// toolsMatcher accepts calls of the listed host tools.
type toolsMatcher struct{ set map[string]struct{} }

func (t toolsMatcher) match(m *matchCtx) bool {
	_, ok := t.set[m.u.call.Tool]
	return ok
}

// commandsMatcher accepts a command unit whose effective command is listed.
type commandsMatcher struct{ set map[string]struct{} }

func (c commandsMatcher) match(m *matchCtx) bool {
	if m.u.kind != unitCommand {
		return false
	}
	_, ok := c.set[m.u.commandName()]
	return ok
}

// commandsNoneMatcher rejects a command unit whose effective command is listed.
type commandsNoneMatcher struct{ set map[string]struct{} }

func (c commandsNoneMatcher) match(m *matchCtx) bool {
	if m.u.kind != unitCommand || m.u.cmd.Dynamic {
		return true
	}
	_, listed := c.set[m.u.commandName()]
	return !listed
}

// argsNotExactMatcher rejects a plain command (no wrapper, nothing dynamic)
// whose arguments, joined by spaces, equal one of the listed vectors. Any
// other shape passes, so an unexpected form keeps the rule in force.
type argsNotExactMatcher struct{ vectors []string }

func (a argsNotExactMatcher) match(m *matchCtx) bool {
	c := m.u.cmd
	if m.u.kind != unitCommand || c == nil || c.Dynamic || len(c.DynamicArgs) > 0 || len(c.GlobArgs) > 0 || len(c.Wrappers) > 0 {
		return true
	}
	return !slices.Contains(a.vectors, strings.Join(c.Args, " "))
}

// wrappersMatcher accepts a command that was unwrapped from a listed wrapper.
type wrappersMatcher struct{ set map[string]struct{} }

func (w wrappersMatcher) match(m *matchCtx) bool {
	if m.u.kind != unitCommand {
		return false
	}
	for _, wr := range m.u.cmd.Wrappers {
		first, _, _ := strings.Cut(wr, " ")
		if _, ok := w.set[lowerBase(first)]; ok {
			m.factVerb = lowerBase(first)
			return true
		}
	}
	return false
}

// wordsMatcher requires the leading positional words to match the patterns.
type wordsMatcher struct {
	pats []string
	ci   bool
}

func (w wordsMatcher) match(m *matchCtx) bool {
	av := m.argv()
	if av == nil || len(av.pos) < len(w.pats) {
		return false
	}
	for i, p := range w.pats {
		if av.pos[i].dynamic || !wild(w.ci, p, av.pos[i].val) {
			return false
		}
	}
	m.factVerb = av.pos[0].val
	return true
}

// verbMatcher requires the first positional word to be one of a set.
type verbMatcher struct{ set map[string]struct{} }

func (v verbMatcher) match(m *matchCtx) bool {
	av := m.argv()
	if av == nil || len(av.pos) == 0 || av.pos[0].dynamic {
		return false
	}
	if _, ok := v.set[av.pos[0].val]; !ok {
		return false
	}
	m.factVerb = av.pos[0].val
	return true
}

// flagsAnyMatcher requires at least one of the flags, and when valuePats is
// set, one present flag whose value matches.
type flagsAnyMatcher struct {
	flags     []string
	valuePats []string
	valueNone []string
	ci        bool
}

func (f flagsAnyMatcher) match(m *matchCtx) bool {
	av := m.argv()
	if av == nil {
		return false
	}
	for _, fl := range f.flags {
		val, ok := av.flags[fl]
		if ok && f.valueOK(val) {
			m.factArg = strings.TrimSpace(fl + " " + val)
			return true
		}
	}
	return false
}

func (f flagsAnyMatcher) valueOK(val string) bool {
	if len(f.valuePats) > 0 && !anyWildCI(f.ci, f.valuePats, val) {
		return false
	}
	return !anyWildCI(f.ci, f.valueNone, val)
}

// flagsAllMatcher requires every flag.
type flagsAllMatcher struct{ flags []string }

func (f flagsAllMatcher) match(m *matchCtx) bool {
	av := m.argv()
	if av == nil {
		return false
	}
	for _, fl := range f.flags {
		if _, ok := av.flags[fl]; !ok {
			return false
		}
	}
	return true
}

// flagsRepeatedMatcher requires the flags, counted together, to be given at
// least twice. A forced action that git or rm repeats on purpose (`-f -f`)
// is a stronger request than the single flag.
type flagsRepeatedMatcher struct{ flags []string }

func (f flagsRepeatedMatcher) match(m *matchCtx) bool {
	av := m.argv()
	if av == nil {
		return false
	}
	n := 0
	for _, fl := range f.flags {
		n += av.seen[fl]
	}
	return n >= repeatedFlagMin
}

// repeatedFlagMin is how often a flag must appear to count as repeated.
const repeatedFlagMin = 2

// flagsNoneMatcher requires that none of the flags is present. A flag that
// is only one of several things an abbreviation may stand for does not count
// as present, so it cannot exempt a command.
type flagsNoneMatcher struct{ flags []string }

func (f flagsNoneMatcher) match(m *matchCtx) bool {
	av := m.argv()
	if av == nil {
		return false
	}
	for _, fl := range f.flags {
		if av.has(fl) {
			return false
		}
	}
	return true
}

func anyWild(pats []string, s string) bool {
	for _, p := range pats {
		if wildMatch(p, s) {
			return true
		}
	}
	return false
}

// wild matches with or without case folding. Patterns are lower-cased at
// build time when the rule is case-insensitive.
func wild(ci bool, pat, s string) bool {
	if ci {
		s = strings.ToLower(s)
	}
	return wildMatch(pat, s)
}

func anyWildCI(ci bool, pats []string, s string) bool {
	for _, p := range pats {
		if wild(ci, p, s) {
			return true
		}
	}
	return false
}
