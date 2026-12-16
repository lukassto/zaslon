package text

import (
	"fmt"
	"strings"
	"unicode"
)

const (
	byteLimit = 0xFF
	bmpLimit  = 0xFFFF
	asciiMax  = 0x7F
)

// hidden reports the characters that can hide or reorder text: control,
// format (bidi and zero width), line and paragraph separators, surrogates,
// private use and unassigned code points.
func hidden(r rune) bool {
	switch {
	case unicode.Is(unicode.Cc, r), unicode.Is(unicode.Cf, r), unicode.Is(unicode.Zl, r),
		unicode.Is(unicode.Zp, r), unicode.Is(unicode.Cs, r), unicode.Is(unicode.Co, r):
		return true
	}
	return !unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Z)
}

func marker(r rune) string {
	switch {
	case r <= byteLimit:
		return fmt.Sprintf("\\x%02x", r)
	case r <= bmpLimit:
		return fmt.Sprintf("<U+%04X>", r)
	}
	return fmt.Sprintf("<U+%06X>", r)
}

// Neutralise replaces hidden characters by visible markers.
func Neutralise(s string) string { return neutralise(s, false) }

// NeutraliseBlock is [Neutralise] for multi-line text: newlines and tabs stay.
func NeutraliseBlock(s string) string { return neutralise(s, true) }

func neutralise(s string, keepLayout bool) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case keepLayout && (r == '\n' || r == '\t'):
			b.WriteRune(r)
		case hidden(r):
			b.WriteString(marker(r))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// CountNonASCII counts the code points above 0x7F.
func CountNonASCII(s string) int {
	n := 0
	for _, r := range s {
		if r > asciiMax {
			n++
		}
	}
	return n
}

// Cut is the result of cutting the middle out of a long text.
type Cut struct {
	Head, Tail string
	Omitted    int
}

// WasCut says whether any text was left out.
func (c Cut) WasCut() bool { return c.Omitted > 0 }

// CutMiddle keeps head and tail when s is longer than above characters.
func CutMiddle(s string, above, head, tail int) Cut {
	r := []rune(s)
	if len(r) <= above {
		return Cut{Head: s}
	}
	return Cut{Head: string(r[:head]), Tail: string(r[len(r)-tail:]), Omitted: len(r) - head - tail}
}
