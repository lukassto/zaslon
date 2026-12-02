package untrusted

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// asciiLimit is where the rules may start: ASCII never counts as invisible,
// which lets the scan skip it without a lookup.
const asciiLimit = 0x80

// runeSet is a list of inclusive code point ranges.
type runeSet [][2]rune

func (s runeSet) has(r rune) bool {
	for _, rg := range s {
		if r >= rg[0] && r <= rg[1] {
			return true
		}
	}
	return false
}

// invisibleSet classifies characters that render as nothing or reorder text.
type invisibleSet struct {
	hidden, afterStart, bidi, allowed runeSet
	runs                              runeSet
	minRun                            int
	categories                        []*unicode.RangeTable
}

// mark is one character that scanLine or Neutralise has to deal with.
type mark struct {
	pos, size int
	r         rune
	c         class
}

type class int

const (
	classNone class = iota
	classHidden
	classBidi
)

// classify says what r is. Rule order matters: hidden ranges and the
// after-start set win over the allowed set, which wins over the categories.
// atStart is true for the first character of a line.
func (v invisibleSet) classify(r rune, atStart bool) class {
	switch {
	case v.hidden.has(r), !atStart && v.afterStart.has(r):
		return classHidden
	case v.bidi.has(r):
		return classBidi
	case v.allowed.has(r):
		return classNone
	}
	if unicode.IsOneOf(v.categories, r) {
		return classHidden
	}
	return classNone
}

// marks lists the hidden and bidirectional characters of one line in order.
// A character of the runs set counts as hidden only inside a run of at least
// minRun of them.
func (v invisibleSet) marks(line string) []mark {
	var out, pending []mark
	flush := func() {
		if len(pending) >= v.minRun {
			out = append(out, pending...)
		}
		pending = pending[:0]
	}
	for i, r := range line {
		if r < asciiLimit {
			flush()
			continue
		}
		if v.runs.has(r) {
			pending = append(pending, mark{i, utf8.RuneLen(r), r, classHidden})
			continue
		}
		flush()
		if c := v.classify(r, i == 0); c != classNone {
			out = append(out, mark{i, utf8.RuneLen(r), r, c})
		}
	}
	flush()
	return out
}

// scanLine reports the hidden and bidirectional characters of one line.
func (v invisibleSet) scanLine(line string) (hidden, bidi []rune) {
	for _, m := range v.marks(line) {
		if m.c == classBidi {
			bidi = append(bidi, m.r)
		} else {
			hidden = append(hidden, m.r)
		}
	}
	return hidden, bidi
}

// codes lists up to f.max distinct code points, never the characters.
func (f codeFormat) list(rs []rune) string {
	seen := map[rune]bool{}
	var parts []string
	for _, r := range rs {
		if seen[r] {
			continue
		}
		seen[r] = true
		if len(parts) == f.max {
			parts = append(parts, f.ellipsis)
			break
		}
		parts = append(parts, f.prefix+hex4(r))
	}
	return strings.Join(parts, " ")
}

func hex4(r rune) string {
	h := strings.ToUpper(strconv.FormatInt(int64(r), 16))
	for len(h) < 4 {
		h = "0" + h
	}
	return h
}
