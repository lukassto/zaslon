package secrets

import (
	"regexp"
	"strings"
)

// matches returns the submatch indexes of the rule in the chunk, capped at the
// per-rule limit.
func (e *ruleEngine) matches(r *rule, re *regexp.Regexp, chunk, lower string) [][]int {
	if r.def.Seeded {
		return seededMatches(re, r.def.Keywords, chunk, lower, e.limits.SeedWindow, e.limits.MaxMatchesPerRule)
	}
	return re.FindAllStringSubmatchIndex(chunk, e.limits.MaxMatchesPerRule)
}

// candidate turns one match into a hit, or reports false when a check
// rejects it.
func (e *ruleEngine) candidate(r *rule, chunk string, base int, loc []int) (hit, bool) {
	ss, se := secretSpan(loc, r.def.Group)
	if se <= ss || strings.Contains(chunk[ss:se], e.limits.Placeholder.Prefix) {
		return hit{}, false
	}
	if r.post != nil {
		var ok bool
		if ss, se, ok = r.post(chunk, loc, ss, se); !ok {
			return hit{}, false
		}
	}
	if r.def.Entropy > 0 && shannon(chunk[ss:se]) <= r.def.Entropy {
		return hit{}, false
	}
	if e.isAllowed(r, allowCheck{text: chunk, ms: loc[0], me: loc[1], secretStart: ss, secretEnd: se}) {
		return hit{}, false
	}
	return hit{Finding{Rule: r.def.ID, Start: base + ss, End: base + se}, r.prio}, true
}

func (e *ruleEngine) isAllowed(r *rule, c allowCheck) bool {
	if allowed(r.allow, c) {
		return true
	}
	global, err := e.idx.global()
	if err != nil {
		return false
	}
	return allowed(global, c)
}

// secretSpan picks the span of the secret inside a submatch index list: the
// configured group, else the first group that took part, else the whole match.
func secretSpan(loc []int, group int) (int, int) {
	if group > 0 && 2*group+1 < len(loc) && loc[2*group] >= 0 {
		return loc[2*group], loc[2*group+1]
	}
	for g := 1; 2*g+1 < len(loc); g++ {
		if loc[2*g] >= 0 && loc[2*g+1] > loc[2*g] {
			return loc[2*g], loc[2*g+1]
		}
	}
	return loc[0], loc[1]
}
