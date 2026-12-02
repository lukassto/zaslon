package shell

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Single-letter escapes of $'...': the letters and the bytes they stand for.
// The two lists have the same order.
const (
	escapeLetters = "abeEfnrtv"
	escapeBytes   = "\a\b\x1b\x1b\f\n\r\t\v"
	// escapeSelf are the characters that an escape leaves as they are.
	escapeSelf = `\'"?`
)

// decodeANSIC decodes the body of a $'...' string the way bash does. The
// parser hands over the raw text between the quotes, escapes untouched.
//
// A NUL produced by an escape ends the string, as in bash, because bash
// strings cannot hold NUL. Escapes that bash leaves alone (an unknown
// \q) are kept as written, backslash included.
func decodeANSIC(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '\\' || i+1 >= len(s) {
			out.WriteByte(s[i])
			i++
			continue
		}
		next, stop := decodeEscape(&out, s, i+1)
		if stop {
			break
		}
		i = next
	}
	return out.String()
}

// decodeEscape decodes the escape whose letter is at s[i]. It returns the
// index after the escape and whether the string ends here (a NUL).
func decodeEscape(out *strings.Builder, s string, i int) (int, bool) {
	e := s[i]
	i++
	if k := strings.IndexByte(escapeLetters, e); k >= 0 {
		out.WriteByte(escapeBytes[k])
		return i, false
	}
	switch {
	case strings.IndexByte(escapeSelf, e) >= 0:
		out.WriteByte(e)
	case e >= '0' && e <= '7':
		return octalEscape(out, s, i)
	case e == 'x':
		return numericEscape(out, s, i, `\x`, 2)
	case e == 'u':
		return numericEscape(out, s, i, `\u`, 4)
	case e == 'U':
		return numericEscape(out, s, i, `\U`, 8)
	case e == 'c':
		return controlEscape(out, s, i)
	default:
		out.WriteByte('\\')
		out.WriteByte(e)
	}
	return i, false
}

// octalEscape decodes \NNN. The first digit is at s[i-1]. Three octal digits
// can exceed 255, bash keeps the low eight bits.
func octalEscape(out *strings.Builder, s string, i int) (int, bool) {
	n, used := parseDigits(s[i-1:], 8, 3)
	b := byte(n & 0xff)
	if b == 0 {
		return i, true
	}
	out.WriteByte(b)
	return i + used - 1, false
}

// numericEscape decodes \xHH, \uHHHH and \UHHHHHHHH. Without a digit the
// escape stays as written (the prefix).
func numericEscape(out *strings.Builder, s string, i int, prefix string, maxLen int) (int, bool) {
	n, used := parseDigits(s[i:], 16, maxLen)
	if used == 0 {
		out.WriteString(prefix)
		return i, false
	}
	i += used
	switch {
	case n == 0:
		return i, true
	case prefix == `\x`:
		out.WriteByte(byte(n & 0xff))
	default:
		writeCodePoint(out, n)
	}
	return i, false
}

// controlEscape decodes \cX, the control character of X.
func controlEscape(out *strings.Builder, s string, i int) (int, bool) {
	if i >= len(s) {
		out.WriteString(`\c`)
		return i, false
	}
	out.WriteByte(s[i] & 0x1f)
	return i + 1, false
}

// parseDigits reads up to maxLen digits in the given base and reports the
// value and how many digits were used.
func parseDigits(s string, base, maxLen int) (n, used int) {
	for used < len(s) && used < maxLen {
		d, err := strconv.ParseUint(s[used:used+1], base, 8)
		if err != nil {
			break
		}
		n = n*base + int(d)
		used++
	}
	return n, used
}

// writeCodePoint writes a code point from \u or \U. Values that are not valid
// code points (surrogates, beyond U+10FFFF) become the replacement character,
// which keeps the output valid text without ever failing.
func writeCodePoint(out *strings.Builder, n int) {
	r := rune(n & 0x1fffff)
	if !utf8.ValidRune(r) {
		r = utf8.RuneError
	}
	out.WriteRune(r)
}
