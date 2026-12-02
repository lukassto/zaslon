package shell

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDecodeANSIC(t *testing.T) {
	tests := []struct{ in, want string }{
		{`rm`, "rm"},
		{`\x72m`, "rm"},
		{`\x7`, "\x07"},
		{`\162\155`, "rm"},
		{`\1`, "\x01"},
		{`r\U0000006d`, "rm"},
		{`\u72`, "r"},
		{`\n\t\r\a\b\e\E\f\v`, "\n\t\r\a\b\x1b\x1b\f\v"},
		{`\\ \' \" \?`, `\ ' " ?`},
		{`a\0b`, "a"},
		{`a\x00b`, "a"},
		{`a\u0000b`, "a"},
		{`\cA\cz`, "\x01\x1a"},
		{`\c`, `\c`},
		{`\q`, `\q`},
		{`\xzz`, `\xzz`},
		{`\uzz`, `\uzz`},
		{`\U110000`, "\ufffd"},
		{`\ud800`, "\ufffd"},
		{`\xe9`, "\xe9"},
		{`trailing\`, `trailing\`},
		{`\400`, ""}, // 0400 octal is 256, bash keeps the low eight bits: NUL ends the string
	}
	for _, tt := range tests {
		got := decodeANSIC(tt.in)
		if got != tt.want {
			t.Errorf("decodeANSIC(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestDecodeANSICNeverBreaksUTF8Unexpectedly(t *testing.T) {
	// Code points that are not valid never produce invalid UTF-8 on their own.
	for _, in := range []string{`\U7fffffff`, `\uD800`, `\UDFFFFFFF`, `\U0010ffff`} {
		if got := decodeANSIC(in); !utf8.ValidString(got) {
			t.Errorf("decodeANSIC(%q) = %q is not valid UTF-8", in, got)
		}
	}
}

func TestSanitizeReason(t *testing.T) {
	maxLen := testLimits().MaxReason
	tests := []struct{ in, want string }{
		{"  plain  ", "plain"},
		{"a\x00b\x1b[31mc", "ab[31mc"},
		{"a\u200bb\u202ec\ufeffd", "abcd"},
		{"a\u2028b\u2029c", "abc"},
		{"a\u00a0b\u3000c", "a b c"},
		{"tab\tsep", "tab sep"},
		{"line\nbreak", "linebreak"},
		{"bad\xffbytes", "badbytes"},
		{strings.Repeat("a", 600), strings.Repeat("a", maxLen)},
		{strings.Repeat("é", 300), strings.Repeat("é", maxLen/2)},
		{"\U000e0041tag", "tag"},
	}
	for _, tt := range tests {
		if got := sanitizeReason(tt.in, maxLen); got != tt.want {
			t.Errorf("sanitizeReason(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestCapBytes(t *testing.T) {
	if got := capBytes("héllo", 2); got != "h" {
		t.Errorf("capBytes must not split a rune, got %q", got)
	}
	if got := capBytes("abc", 10); got != "abc" {
		t.Errorf("got %q", got)
	}
}

func TestIsObscuring(t *testing.T) {
	for _, r := range []rune{'\x00', '\x1b', '\r', '\x7f', '\u0085', '\u200b', '\u202e', '\u2066', '\u00a0', '\u3000', '\u2028', '\ufeff', '\U000e0041'} {
		if !isObscuring(r) {
			t.Errorf("%U must be obscuring", r)
		}
	}
	for _, r := range []rune{'a', ' ', '\t', '\n', 'é', '日', '~', '€'} {
		if isObscuring(r) {
			t.Errorf("%U must not be obscuring", r)
		}
	}
}
