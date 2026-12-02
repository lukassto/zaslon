package untrusted

import (
	"strconv"
	"unicode"
)

func newInvisibleSet(cfg Config) (invisibleSet, error) {
	in := cfg.Invisible
	var v invisibleSet
	sets := []struct {
		name string
		src  [][2]int
		dst  *runeSet
	}{
		{"hidden", in.Hidden, &v.hidden},
		{"hidden_after_start", in.HiddenAfterStart, &v.afterStart},
		{"bidi", in.Bidi, &v.bidi},
		{"allowed", in.Allowed, &v.allowed},
	}
	for _, s := range sets {
		rs, err := toRuneSet(s.name, s.src)
		if err != nil {
			return v, err
		}
		*s.dst = rs
	}
	if err := checkOverlap(v); err != nil {
		return v, err
	}
	if err := setRuns(&v, in.HiddenRuns.Min, in.HiddenRuns.Ranges); err != nil {
		return v, err
	}
	for _, name := range in.HiddenCategories {
		table, ok := unicode.Categories[name]
		if !ok {
			return v, fail("category_unknown", "name", name)
		}
		v.categories = append(v.categories, table)
	}
	return v, nil
}

// toRuneSet validates ranges: ordered, inside Unicode, outside ASCII.
func toRuneSet(name string, src [][2]int) (runeSet, error) {
	out := make(runeSet, 0, len(src))
	for i, rg := range src {
		idx := strconv.Itoa(i + 1)
		switch {
		case rg[0] > rg[1] || rg[1] > unicode.MaxRune || rg[0] < 0:
			return nil, fail("range_invalid", "name", name, "index", idx)
		case rg[0] < asciiLimit:
			return nil, fail("range_ascii", "name", name, "index", idx)
		}
		out = append(out, [2]rune{rune(rg[0]), rune(rg[1])}) //nolint:gosec // both bounds were checked against 0 and unicode.MaxRune above
	}
	return out, nil
}

// checkOverlap rejects a code point that two classes claim, except that
// "allowed" may repeat a hidden_after_start point: that is how a BOM at the
// start of a line stays allowed.
func checkOverlap(v invisibleSet) error {
	pairs := []struct {
		an, bn string
		a, b   runeSet
	}{
		{"hidden", "bidi", v.hidden, v.bidi},
		{"hidden", "allowed", v.hidden, v.allowed},
		{"bidi", "allowed", v.bidi, v.allowed},
		{"hidden", "hidden_after_start", v.hidden, v.afterStart},
		{"bidi", "hidden_after_start", v.bidi, v.afterStart},
	}
	for _, p := range pairs {
		if shares(p.a, p.b) {
			return fail("range_overlap", "name", p.an, "other", p.bn)
		}
	}
	return nil
}

func shares(a, b runeSet) bool {
	for _, x := range a {
		for _, y := range b {
			if x[0] <= y[1] && y[0] <= x[1] {
				return true
			}
		}
	}
	return false
}

// setRuns validates the characters that count as hidden only in a row.
func setRuns(v *invisibleSet, minRun int, ranges [][2]int) error {
	if len(ranges) == 0 {
		return nil
	}
	if minRun < 2 {
		return fail("runs_invalid")
	}
	rs, err := toRuneSet("hidden_runs", ranges)
	if err != nil {
		return err
	}
	v.runs, v.minRun = rs, minRun
	return nil
}
