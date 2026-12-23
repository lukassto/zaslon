package policy

// operandsAnyMatcher requires an operand that matches a pattern. With dynamic
// set, an operand that cannot be resolved counts as a match, because it could
// be anything.
type operandsAnyMatcher struct {
	pats    []string
	dynamic bool
	ci      bool
}

func (o operandsAnyMatcher) match(m *matchCtx) bool {
	for _, op := range m.operands() {
		if o.dynamic && op.dynamic || anyWildCI(o.ci, o.pats, op.val) {
			m.factArg = op.val
			return true
		}
	}
	return false
}

// operandsAllMatcher requires every pattern to match at least one operand.
type operandsAllMatcher struct {
	pats []string
	ci   bool
}

func (o operandsAllMatcher) match(m *matchCtx) bool {
	ops := m.operands()
	for _, p := range o.pats {
		hit := false
		for _, op := range ops {
			if wild(o.ci, p, op.val) {
				m.factArg = op.val
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	return true
}

// operandLastMatcher requires the last positional argument to match a pattern.
type operandLastMatcher struct {
	pats []string
	ci   bool
}

func (o operandLastMatcher) match(m *matchCtx) bool {
	ops := m.operands()
	if len(ops) == 0 {
		return false
	}
	last := ops[len(ops)-1]
	if !anyWildCI(o.ci, o.pats, last.val) {
		return false
	}
	m.factArg = last.val
	return true
}

// operandFirstMatcher judges the first positional argument alone: it must match
// one of the patterns (when given) and none of the exempt ones. A call
// without operands never matches.
type operandFirstMatcher struct {
	pats, exempt []string
	ci           bool
}

func (o operandFirstMatcher) match(m *matchCtx) bool {
	ops := m.operands()
	if len(ops) == 0 {
		return false
	}
	first := ops[0]
	if len(o.pats) > 0 && !anyWildCI(o.ci, o.pats, first.val) {
		return false
	}
	if anyWildCI(o.ci, o.exempt, first.val) {
		return false
	}
	m.factArg = first.val
	return true
}

// stdinAnyMatcher requires the body of a heredoc or here-string of the command
// to match a pattern, and to match none of the exempting patterns. A command
// without such a body never matches.
type stdinAnyMatcher struct {
	pats []string
	none []string
	ci   bool
}

func (s stdinAnyMatcher) match(m *matchCtx) bool {
	if m.u.kind != unitCommand || m.u.cmd == nil {
		return false
	}
	for _, r := range m.u.cmd.Redirects {
		if (r.Op == "<<" || r.Op == "<<-" || r.Op == "<<<") && anyWildCI(s.ci, s.pats, r.Body) && !anyWildCI(s.ci, s.none, r.Body) {
			m.factArg = "standard input"
			return true
		}
	}
	return false
}

// assignsAnyMatcher requires a prefix assignment (NAME=value) of the command
// that matches a pattern. A command without assignments never matches.
type assignsAnyMatcher struct {
	pats []string
	ci   bool
}

func (a assignsAnyMatcher) match(m *matchCtx) bool {
	if m.u.kind != unitCommand || m.u.cmd == nil {
		return false
	}
	for _, as := range m.u.cmd.Assigns {
		if anyWildCI(a.ci, a.pats, as) {
			m.factArg = as
			return true
		}
	}
	return false
}

// assignsUnknownMatcher requires an assignment of the command whose name
// matches a pattern and whose value holds an expansion that is not known.
type assignsUnknownMatcher struct {
	pats []string
	ci   bool
}

func (a assignsUnknownMatcher) match(m *matchCtx) bool {
	if m.u.kind != unitCommand || m.u.cmd == nil {
		return false
	}
	for _, name := range m.u.cmd.UnknownAssigns {
		if anyWildCI(a.ci, a.pats, name) {
			m.factArg = name
			return true
		}
	}
	return false
}

// operandsNoneMatcher requires that no operand matches a pattern.
type operandsNoneMatcher struct {
	pats []string
	ci   bool
}

func (o operandsNoneMatcher) match(m *matchCtx) bool {
	for _, op := range m.operands() {
		if anyWildCI(o.ci, o.pats, op.val) {
			return false
		}
	}
	return m.argv() != nil
}

// operandsMaxMatcher limits the number of operands.
type operandsMaxMatcher struct{ max int }

func (o operandsMaxMatcher) match(m *matchCtx) bool {
	return m.argv() != nil && len(m.operands()) <= o.max
}

// targetMatcher requires an operand whose target class is listed.
type targetMatcher struct {
	classes map[string]struct{}
	model   *targetModel
}

func (t targetMatcher) match(m *matchCtx) bool {
	for _, op := range m.operands() {
		if t.hits(op, m.u.env) {
			m.factArg = op.val
			m.factPath = op.val
			return true
		}
	}
	return false
}

// hits reports whether the operand has a listed class: its ordinary class or,
// for the session classes, the place of the session it lies in.
func (t targetMatcher) hits(op operand, env *pathEnv) bool {
	if _, ok := t.classes[t.model.classify(op, env)]; ok {
		return true
	}
	if len(t.classes) == 0 {
		return false
	}
	for _, c := range env.sessionClasses(op) {
		if _, ok := t.classes[c]; ok {
			return true
		}
	}
	return false
}

// lastClassNoneMatcher requires that the last operand does not point to one of
// the listed classes. Only the last operand counts, so a value that follows a
// key is judged and the key itself is not.
type lastClassNoneMatcher struct{ inner targetMatcher }

func (l lastClassNoneMatcher) match(m *matchCtx) bool {
	ops := m.operands()
	if len(ops) == 0 {
		return true
	}
	return !l.inner.hits(ops[len(ops)-1], m.u.env)
}

// hostsAnyMatcher requires a host that matches a pattern.
type hostsAnyMatcher struct {
	pats []string
	bare bool
}

func (h hostsAnyMatcher) match(m *matchCtx) bool {
	for _, host := range m.u.hosts(h.bare, m.operands()) {
		if anyWild(h.pats, host) {
			m.factHost = host
			return true
		}
	}
	return false
}

// hostsOtherMatcher requires that some host is not in the list, or that no
// host could be found at all, which is treated as a remote one.
type hostsOtherMatcher struct {
	pats       []string
	bare       bool
	noHostIsIt bool
	unknown    string
}

func (h hostsOtherMatcher) match(m *matchCtx) bool {
	hosts := m.u.hosts(h.bare, m.operands())
	if len(hosts) == 0 {
		m.factHost = h.unknown
		return h.noHostIsIt
	}
	for _, host := range hosts {
		if !anyWild(h.pats, host) {
			m.factHost = host
			return true
		}
	}
	return false
}

// pathsMatcher requires a path access that matches a glob (or, when negate
// is set, that none does). Symbolic links are resolved and both spellings are
// checked.
type pathsMatcher struct {
	pats   []pathPat
	access string
	negate bool
	// rule is the id of the rule that owns the matcher. A grant relaxes the
	// matcher of the rule it names, never a matcher that excludes paths.
	rule string
}

func (p pathsMatcher) match(m *matchCtx) bool {
	hit, path := p.find(m)
	if p.negate {
		return !hit
	}
	if hit {
		m.factPath = path
	}
	return hit
}

func (p pathsMatcher) find(m *matchCtx) (bool, string) {
	env := m.u.env
	for _, a := range m.u.accesses() {
		if p.access == "read" && a.write || p.access == "write" && !a.write {
			continue
		}
		forms := env.variants(a.path)
		if !p.anyMatch(forms, env) || p.granted(m.u, a, forms) {
			continue
		}
		return true, a.path
	}
	return false, ""
}

func (p pathsMatcher) anyMatch(forms []string, env *pathEnv) bool {
	for _, v := range forms {
		for _, pp := range p.pats {
			if pp.matchesIn(v, env) {
				return true
			}
		}
	}
	return false
}

// granted says that an owner grant lets this write pass the rule. It looks at
// writes only, at the rule that owns the matcher, and asks for every form of
// the path, so a link that leads out of the granted directory is not covered.
func (p pathsMatcher) granted(u *unit, a access, forms []string) bool {
	return u.grants != nil && !p.negate && a.write && p.rule != "" && u.grants.Covers(p.rule, forms, u.env.fold)
}
