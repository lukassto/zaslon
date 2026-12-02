package secrets

import "strings"

// Redact returns s with every secret-shaped span replaced by a typed
// placeholder such as [REDACTED:aws-access-token], and the findings in input
// order. Findings never overlap: overlapping spans are merged into one, and
// the merged span keeps the id of the most specific rule. Their offsets always
// refer to s, the original input, whatever the number of passes.
//
// Redact runs in time linear in len(s) (all regular expressions are RE2,
// everything else is single pass), never panics on any input, and is
// idempotent: Redact(out) returns out. To get there it repeats its pass on its
// own output until a pass finds nothing new, at most MaxPasses times in all.
// Clean input costs exactly one pass. The input is scanned in chunks with a
// small overlap up to the maximum input size; the remainder becomes one
// RuleOversize placeholder. When the rules cannot be loaded the whole input is
// replaced by one RuleScanLimit placeholder: unknown input is never passed
// through.
func (r *Redactor) Redact(s string) (string, []Finding) {
	if s == "" {
		return s, nil
	}
	eng, err := r.rules.get(r.buildRules)
	if err != nil {
		return r.replace(s, []Finding{{Rule: r.limits.SystemRules.ScanLimit, Start: 0, End: len(s)}})
	}
	hits := r.firstPass(eng, s)
	findings := mergeHits(hits, len(s))
	if len(findings) == 0 {
		return s, nil
	}
	return r.settle(eng, s, hits, findings)
}

// firstPass scans the original input, with the oversize tail marked.
func (r *Redactor) firstPass(eng *ruleEngine, s string) []hit {
	scan, tail := s, ""
	if len(s) > r.limits.MaxInput {
		scan, tail = s[:r.limits.MaxInput], s[r.limits.MaxInput:]
	}
	hits := r.scanText(eng, scan)
	if tail != "" {
		hits = append(hits, hit{Finding{Rule: r.limits.SystemRules.Oversize, Start: len(scan), End: len(s)}, r.limits.Priorities.Generic})
	}
	return hits
}

// scanText gathers the hits of one pass over text: the regex rules per chunk,
// the structural scanners over the whole text, the secrets hidden in encoded
// spans and the repeats of what was found.
func (r *Redactor) scanText(eng *ruleEngine, text string) []hit {
	hits := r.collect(eng, text)
	hits = append(hits, r.decodedHits(eng, text)...)
	if extra := r.repeat.find(text, mergeHits(hits, len(text))); len(extra) > 0 {
		hits = append(hits, extra...)
	}
	return hits
}

// settle repeats the pass on the output until it finds nothing new. Hits found
// in an output are mapped back through the placeholders to offsets in the
// original input and merged with everything found so far, so the findings
// stay relative to s and the output is always s with exactly those findings
// replaced. When the pass bound is hit the last consistent pair is returned.
func (r *Redactor) settle(eng *ruleEngine, s string, hits []hit, findings []Finding) (string, []Finding) {
	out, _ := r.replace(s, findings)
	for pass := 1; pass < r.limits.MaxPasses; pass++ {
		more := r.scanText(eng, out)
		if len(more) == 0 {
			break
		}
		mapped := r.mapBack(more, findings, len(s))
		next := mergeHits(append(hits, mapped...), len(s))
		if sameFindings(next, findings) {
			break
		}
		hits, findings = append(hits, mapped...), next
		out, _ = r.replace(s, findings)
	}
	return out, findings
}

func sameFindings(a, b []Finding) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// collect gathers the hits of the regex rules over every chunk and of the
// structural scanners over the whole text.
func (r *Redactor) collect(eng *ruleEngine, scan string) []hit {
	return r.scan.scan(scan, r.collectRules(eng, scan))
}

// collectRules gathers the hits of the regex rules over every chunk.
func (r *Redactor) collectRules(eng *ruleEngine, scan string) []hit {
	var hits []hit
	size, overlap := r.limits.ChunkSize, r.limits.ChunkOverlap
	for start := 0; start < len(scan); start += size {
		end := min(start+size+overlap, len(scan))
		hits = eng.run(scan[start:end], start, hits)
	}
	return hits
}

// replace writes s with every finding replaced by its placeholder.
func (r *Redactor) replace(s string, findings []Finding) (string, []Finding) {
	ph := r.limits.Placeholder
	var b strings.Builder
	b.Grow(len(s))
	prev := 0
	for _, f := range findings {
		b.WriteString(s[prev:f.Start])
		b.WriteString(ph.Prefix)
		b.WriteString(f.Rule)
		b.WriteString(ph.Suffix)
		prev = f.End
	}
	b.WriteString(s[prev:])
	return b.String(), findings
}
