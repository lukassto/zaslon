package cmdsummary

import (
	"slices"
	"strconv"
	"unicode/utf8"
)

// fit orders and shortens the steps to limit runes. Routine steps drop out
// first, last first, then notable ones; a dangerous step is never cut or
// dropped, so the summary may then be longer than limit. When something was
// dropped the dangerous steps stand first, and the dropped steps are counted.
func (r *run) fit(limit int) []Segment {
	cur := slices.Clone(r.steps)
	dropped := 0
	for _, w := range []Weight{Routine, Notable} {
		for r.length(cur, dropped) > limit && len(cur) > 1 {
			i := lastOf(cur, w)
			if i < 0 {
				break
			}
			cur = slices.Delete(cur, i, i+1)
			dropped++
		}
	}
	if dropped > 0 {
		slices.SortStableFunc(cur, func(a, b step) int { return int(b.weight) - int(a.weight) })
	}
	out := make([]Segment, 0, len(cur)+1)
	for _, s := range cur {
		out = append(out, Segment{Text: s.text, Weight: s.weight})
	}
	if dropped > 0 {
		out = append(out, Segment{Text: r.moreSteps(dropped), Weight: Routine})
	}
	if len(out) == 1 && out[0].Weight != Danger {
		out[0].Text = cutRunes(out[0].Text, limit-1)
	}
	return out
}

func (r *run) moreSteps(n int) string { return r.text("more_steps", "n", strconv.Itoa(n)) }

// lastOf is the index of the last step of the weight, or -1.
func lastOf(steps []step, w Weight) int {
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].weight == w {
			return i
		}
	}
	return -1
}

// length is the length in runes of the steps as they are joined.
func (r *run) length(steps []step, dropped int) int {
	n := 0
	for i, s := range steps {
		if i > 0 {
			n += utf8.RuneCountInString(stepSeparator)
		}
		n += utf8.RuneCountInString(s.text)
	}
	if dropped > 0 {
		n += utf8.RuneCountInString(stepSeparator + r.moreSteps(dropped))
	}
	return n
}
