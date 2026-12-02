package taint

import (
	"strings"
	"unicode/utf8"
)

// replacement stands for each invalid UTF-8 sequence in a stored label.
const replacement = "�"

// truncate shortens s to at most n bytes without splitting a rune and replaces
// invalid UTF-8, so stored labels are always valid, bounded text.
func truncate(s string, n int) string {
	s = strings.ToValidUTF8(s, replacement)
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
