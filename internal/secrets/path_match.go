package secrets

// matchCandidate finds the best catalogue rule for one reading.
func (m *pathMatcher) matchCandidate(c pathReading) (PathMatch, bool) {
	var low, weak *PathMatch
	for i := range m.rules {
		r := &m.rules[i]
		level := m.ruleLevel(r, c)
		if level == levelNone {
			continue
		}
		pm := PathMatch{Rule: r.id, Category: r.category, Why: r.why, Low: r.low, Ambiguous: level == levelWeak}
		if c.glob {
			pm.Rule += m.p.GlobSuffix
		}
		switch {
		case r.low:
			if low == nil {
				low = &pm
			}
		case pm.Ambiguous:
			if weak == nil {
				weak = &pm
			}
		default:
			return pm, true
		}
	}
	// An ambiguous hit outranks a low one: it still asks, a low one does not.
	if weak != nil {
		return *weak, true
	}
	if low != nil {
		return *low, true
	}
	return PathMatch{}, false
}

// ruleLevel is the best agreement of the rule's patterns with the reading, or
// levelNone when the rule does not apply.
func (m *pathMatcher) ruleLevel(r *credentialRule, c pathReading) int {
	level := m.anyLevel(r.patterns, c)
	if level == levelNone {
		return levelNone
	}
	// A glob that could expand to an excluded name could expand to a real
	// one too, so exclusions apply to concrete paths only.
	if !c.glob && m.anyLevel(r.except, c) != levelNone {
		return levelNone
	}
	return level
}

func (m *pathMatcher) anyLevel(patterns []pathPattern, c pathReading) int {
	best := levelNone
	for _, p := range patterns {
		best = max(best, m.patternLevel(p, c))
		if best == levelStrong {
			break
		}
	}
	return best
}

// patternLevel decides whether pattern p and the path reading can describe
// the same file. A path of unknown location (relative, or below an unresolved
// variable) is compared from the start of a rooted pattern, so
// .aws/credentials and ../../.aws/credentials match ~/.aws/credentials while a
// bare "credentials" or "config" does not: without a working directory those
// names say nothing.
func (m *pathMatcher) patternLevel(p pathPattern, c pathReading) int {
	psegs := p.segs
	if m.fold {
		psegs = p.lsegs
	}
	if p.root != rootAny && c.root != rootAny && p.root != c.root {
		return levelNone
	}
	rooted := p.root != rootAny
	switch {
	case segsIntersect(psegs, c.segs, rooted, levelStrong):
		return levelStrong
	case segsIntersect(psegs, c.segs, rooted, levelWeak):
		return levelWeak
	}
	return levelNone
}
