package policy

import "fmt"

// pathClassMatcher requires a file tool whose path has a listed target class.
// Shell commands judge their operands with targetMatcher; this is the same
// question for the path a tool such as Grep was given.
type pathClassMatcher targetMatcher

func (p pathClassMatcher) match(m *matchCtx) bool {
	if m.u.kind != unitFile {
		return false
	}
	op := operand{val: m.u.path}
	if !targetMatcher(p).hits(op, m.u.env) {
		return false
	}
	m.factPath, m.factArg = m.u.path, m.u.path
	return true
}

// inputPatternMatcher requires the "pattern" field of the tool input, the
// text a search tool looks for, to match a wildcard. Matching is case
// insensitive because a search for "Password" is the same search.
type inputPatternMatcher struct{ pats []string }

func (i inputPatternMatcher) match(m *matchCtx) bool {
	s, ok := m.u.call.Input["pattern"].(string)
	return ok && anyWildCI(true, i.pats, s)
}

func buildPathClass(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.PathClassAny) == 0 {
		return nil, nil
	}
	set, err := d.expandSet(spec.PathClassAny, false)
	if err != nil {
		return nil, err
	}
	for c := range set {
		if severity(c) >= len(targetClassNames()) {
			return nil, fmt.Errorf("unknown target class %q", c)
		}
	}
	return one(pathClassMatcher{classes: set, model: d.targets}, nil)
}

func buildInputPattern(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.InputPatternAny) == 0 {
		return nil, nil
	}
	pats, err := d.expand(spec.InputPatternAny)
	return one(inputPatternMatcher{pats: lowerIf(true, pats)}, err)
}
