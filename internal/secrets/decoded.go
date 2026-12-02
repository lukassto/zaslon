package secrets

import (
	"slices"

	"github.com/lukassto/zaslon/internal/decode"
)

// decodedHits finds secrets that were encoded to evade the plain scan. Every
// decoded variant of the text goes through the same rules as the text itself;
// when one matches, the encoded span in the original is the hit, with the rule
// of the strongest match, so the output shows the typed placeholder in place
// of the encoding. Spans that decode to nothing a rule knows are left alone,
// which is why an image or a token that holds no secret stays readable.
//
// Hits found here are part of scanText, so the later passes of Redact run
// them on the output as well and idempotence holds without extra work.
func (r *Redactor) decodedHits(eng *ruleEngine, text string) []hit {
	dec, err := r.dec.get(decode.Default)
	if err != nil {
		return []hit{{Finding{Rule: r.limits.SystemRules.ScanLimit, Start: 0, End: len(text)}, r.limits.Priorities.Generic}}
	}
	floor, _ := r.limits.Decode.Priority(r.limits.Priorities) // validated at load
	var out []hit
	dec.Walk(text, func(v decode.Variant) bool {
		var best hit
		for _, h := range r.scanVariant(eng, v) {
			if h.prio >= floor && outranks(h, best) {
				best = h
			}
		}
		if best.Rule == "" {
			return false
		}
		out = append(out, hit{Finding{Rule: best.Rule, Start: v.Start, End: v.End}, best.prio})
		return true
	})
	return out
}

// scanVariant runs the rules over one decoded variant. A variant that comes
// only from a decoder in decode.regex_only gets the regex rules without the
// structural scanners: reversal produces a variant for every long word, and a
// multi-line construct never survives it.
func (r *Redactor) scanVariant(eng *ruleEngine, v decode.Variant) []hit {
	if len(v.Codecs) > 0 && !slices.ContainsFunc(v.Codecs, func(c string) bool { return !slices.Contains(r.limits.Decode.RegexOnly, c) }) {
		return r.collectRules(eng, v.Text)
	}
	return r.collect(eng, v.Text)
}
