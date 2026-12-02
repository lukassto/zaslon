package secrets

import (
	"strings"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// repeater hunts for further occurrences of values that were already
// identified as secrets. A token found next to its name in one place is
// usually printed again elsewhere without context (echoed, logged, passed on
// a command line), and the context rules cannot see those. The result is a
// best effort within the configured bounds; the rules themselves never depend
// on it.
type repeater struct {
	p    spec.Repeat
	skip map[string]bool
	prio int
}

func newRepeater(l *spec.Limits) *repeater {
	r := &repeater{p: l.Repeat, skip: make(map[string]bool, len(l.Repeat.Skip)), prio: l.Priorities.Generic}
	for _, key := range l.Repeat.Skip {
		if id, ok := l.SystemRules.Lookup(key); ok {
			r.skip[id] = true
		}
	}
	return r
}

// find returns the extra hits for the repeated secrets of findings in text.
func (r *repeater) find(text string, findings []Finding) []hit {
	if len(text) > r.p.MaxScan {
		return nil
	}
	var out []hit
	seen := make(map[string]struct{})
	for _, f := range findings {
		n := f.End - f.Start
		if n < r.p.MinLen || n > r.p.MaxLen || r.skip[f.Rule] {
			continue
		}
		v := text[f.Start:f.End]
		if _, dup := seen[v]; dup {
			continue
		}
		if len(seen) == r.p.MaxSecrets {
			break
		}
		seen[v] = struct{}{}
		out = r.occurrences(text, f, out)
	}
	return out
}

// occurrences appends a hit for every other place the secret of f appears.
func (r *repeater) occurrences(text string, f Finding, out []hit) []hit {
	n := f.End - f.Start
	v := text[f.Start:f.End]
	count := 0
	for i := 0; i < len(text) && count < r.p.MaxPerSecret; {
		j := strings.Index(text[i:], v)
		if j < 0 {
			break
		}
		at := i + j
		if at != f.Start {
			out = append(out, hit{Finding{Rule: f.Rule, Start: at, End: at + n}, r.prio})
			count++
		}
		i = at + n
	}
	return out
}
