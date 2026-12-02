package shell

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// sanitizeReason removes what could hide or forge text in a prompt or log:
// control characters, invisible formatting characters (zero width, bidi),
// line and paragraph separators. Exotic spaces become plain spaces. The result
// is trimmed and cut at maxLen bytes on a rune boundary.
func sanitizeReason(s string, maxLen int) string {
	s = strings.ToValidUTF8(s, "")
	dropped := []*unicode.RangeTable{unicode.Cf, unicode.Zl, unicode.Zp, unicode.Co, unicode.Cs}
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Zs, r), r == '\t':
			b.WriteByte(' ')
		case unicode.IsControl(r), unicode.IsOneOf(dropped, r):
			continue
		default:
			b.WriteRune(r)
		}
	}
	return capBytes(strings.TrimSpace(b.String()), maxLen)
}

// capBytes cuts s to at most n bytes without splitting a rune.
func capBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// isObscuring reports whether r can hide or reorder text for a human
// reviewer: control characters other than tab and newline, DEL and C1
// controls, bidirectional controls and other format characters (zero width
// space, tag characters), and every space that is not a plain space.
func isObscuring(r rune) bool {
	if r < utf8.RuneSelf {
		// ASCII: only control characters and DEL are obscuring.
		return (r < ' ' && r != '\t' && r != '\n') || r == 0x7f
	}
	return unicode.IsControl(r) || unicode.IsOneOf(obscuringTables(), r)
}

// obscuringTables are the Unicode categories of invisible formatting and
// separators.
func obscuringTables() []*unicode.RangeTable {
	return []*unicode.RangeTable{unicode.Cf, unicode.Zs, unicode.Zl, unicode.Zp}
}

// hasObscuring reports whether s contains an obscuring rune. Invalid UTF-8 is
// not by itself obscuring: bash treats such bytes as ordinary bytes.
func hasObscuring(s string) bool {
	for _, r := range s {
		if isObscuring(r) {
			return true
		}
	}
	return false
}
