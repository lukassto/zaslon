package update

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// cleanNotes makes release notes safe to print on a terminal. The notes come
// from the network, so escape sequences (which can rewrite the screen or fake
// a prompt) and bidirectional or other format characters are replaced, and the
// text is cut at limit bytes on a rune boundary.
func cleanNotes(s string, limit int) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError:
			b.WriteRune('?')
		default:
			b.WriteRune(r)
		}
		if b.Len() >= limit {
			break
		}
	}
	out := b.String()
	for len(out) > limit {
		_, size := utf8.DecodeLastRuneInString(out)
		out = out[:len(out)-size]
	}
	return strings.TrimSpace(out)
}
