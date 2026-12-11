package secrets

import (
	"strings"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// ruleEngine runs the regex rules over chunks of text. It is built once per
// Redactor and read-only afterwards, so concurrent calls are safe.
type ruleEngine struct {
	idx    *ruleIndex
	limits spec.Limits
	// failID is the rule id of spans that are redacted because they could not be scanned.
	failID string
}

func newRuleEngine(idx *ruleIndex, limits spec.Limits) *ruleEngine {
	return &ruleEngine{idx: idx, limits: limits, failID: limits.SystemRules.ScanLimit}
}

// run runs every rule whose keyword occurs in the chunk and appends the hits,
// with offsets shifted by base.
func (e *ruleEngine) run(chunk string, base int, out []hit) []hit {
	return e.runOnly(chunk, base, out, nil)
}

// runOnly is run limited to the rules in keep. A nil keep means every rule.
func (e *ruleEngine) runOnly(chunk string, base int, out []hit, keep map[*rule]struct{}) []hit {
	lower := asciiLower(chunk)
	seen := make(map[*rule]struct{}, 16)
	run := func(r *rule) {
		if _, ok := seen[r]; ok {
			return
		}
		if _, ok := keep[r]; keep != nil && !ok {
			return
		}
		seen[r] = struct{}{}
		out = e.scanRule(r, chunk, lower, base, out)
	}
	for _, r := range e.idx.always {
		run(r)
	}
	for _, k := range e.idx.keywords {
		if strings.Contains(lower, k.keyword) {
			for _, r := range k.rules {
				run(r)
			}
		}
	}
	return out
}

// scanRule evaluates one rule on one chunk.
func (e *ruleEngine) scanRule(r *rule, chunk, lower string, base int, out []hit) []hit {
	re, err := r.compile()
	if err != nil {
		// A rule that cannot run must not silently stop protecting: the whole
		// chunk is redacted instead.
		return append(out, e.chunkHit(base, len(chunk)))
	}
	matches := e.matches(r, re, chunk, lower)
	for _, loc := range matches {
		if h, ok := e.candidate(r, chunk, base, loc); ok {
			out = append(out, h)
		}
	}
	if len(matches) == e.limits.MaxMatchesPerRule {
		// Cap reached: more secrets may follow. Dropping them silently would
		// leak, so everything after the last match is redacted as one span.
		if last := matches[len(matches)-1][1]; last < len(chunk) {
			out = append(out, hit{Finding{Rule: e.failID, Start: base + last, End: base + len(chunk)}, e.limits.Priorities.Generic})
		}
	}
	return out
}

func (e *ruleEngine) chunkHit(base, n int) hit {
	return hit{Finding{Rule: e.failID, Start: base, End: base + n}, e.limits.Priorities.Generic}
}
