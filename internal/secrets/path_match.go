package secrets

// matchCandidate finds the best catalogue rule for one reading.
func (m *pathMatcher) matchCandidate(c pathReading) (PathMatch, bool) {
	var low *PathMatch
	for i := range m.rules {
		r := &m.rules[i]
		if !m.ruleMatches(r, c) {
			continue
		}
		pm := PathMatch{Rule: r.id, Category: r.category, Why: r.why, Low: r.low}
		if c.glob {
			pm.Rule += m.p.GlobSuffix
		}
		if !r.low {
			return pm, true
		}
		if low == nil {
			low = &pm
		}
	}
	if low != nil {
		return *low, true
	}
	return PathMatch{}, false
}

func (m *pathMatcher) ruleMatches(r *credentialRule, c pathReading) bool {
	if !m.anyMatches(r.patterns, c) {
		return false
	}
	// A glob that could expand to an excluded name could expand to a real
	// one too, so exclusions apply to concrete paths only.
	return c.glob || !m.anyMatches(r.except, c)
}

func (m *pathMatcher) anyMatches(patterns []pathPattern, c pathReading) bool {
	for _, p := range patterns {
		if m.patternMatches(p, c) {
			return true
		}
	}
	return false
}

// patternMatches decides whether pattern p and the path reading can describe
// the same file. A path of unknown location (relative, or below an unresolved
// variable) is compared from the start of a rooted pattern, so
// .aws/credentials and ../../.aws/credentials match ~/.aws/credentials while a
// bare "credentials" or "config" does not: without a working directory those
// names say nothing.
func (m *pathMatcher) patternMatches(p pathPattern, c pathReading) bool {
	psegs := p.segs
	if m.fold {
		psegs = p.lsegs
	}
	if p.root != rootAny && c.root != rootAny && p.root != c.root {
		return false
	}
	return segsIntersect(psegs, c.segs, p.root != rootAny)
}
