package canary

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxNameLength = 255

// validName reports whether s is a plain file name: no separator, no dot
// segment, no control character, bounded length.
func validName(s string) bool {
	if s == "" || s == "." || s == ".." || len(s) > maxNameLength {
		return false
	}
	return isPlainText(s) && !strings.ContainsAny(s, `/\:`)
}

// isPlainText reports whether s is valid UTF-8 without control, format or
// unassigned runes, so a name or path cannot hide characters.
func isPlainText(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) })
}

// isPrintableASCII reports whether every byte is in 0x20..0x7e.
func isPrintableASCII(s string) bool {
	for i := range len(s) {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// isFileSafe reports whether s is made of lower case letters, digits, dash and underscore.
func isFileSafe(s string) bool {
	for i := range len(s) {
		c := s[i]
		ok := c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

// isASCII reports whether every byte is below 0x80.
func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}
