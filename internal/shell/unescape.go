package shell

import "strings"

// unescapeBare removes the backslashes of an unquoted literal. It reports
// whether an unescaped glob character remains.
func unescapeBare(s string) (string, bool) {
	if !strings.Contains(s, `\`) {
		return s, hasGlobMeta(s)
	}
	var out strings.Builder
	glob := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' {
			i = skipEscaped(&out, s, i)
			continue
		}
		glob = glob || c == '*' || c == '?' || (c == '[' && strings.Contains(s[i:], "]"))
		out.WriteByte(c)
	}
	return out.String(), glob
}

// skipEscaped handles the backslash at s[i] of an unquoted literal: the next
// character is kept, except a newline, which is a line continuation. It
// returns the index of the last character it consumed.
func skipEscaped(out *strings.Builder, s string, i int) int {
	if i+1 >= len(s) {
		return i
	}
	i++
	if s[i] != '\n' {
		out.WriteByte(s[i])
	}
	return i
}

// hasGlobMeta reports whether s contains a glob character that bash would act
// on. A lone [ (the test command) is not a pattern, a bracket expression needs
// its closing ].
func hasGlobMeta(s string) bool {
	if strings.ContainsAny(s, "*?") {
		return true
	}
	i := strings.IndexByte(s, '[')
	return i >= 0 && strings.Contains(s[i:], "]")
}

// unescapeDouble applies the backslash rules of double quotes: only $ ` " \
// and newline are escapable.
func unescapeDouble(s string) string { return unescapeIn(s, "$`\"\\") }

// unescapeHeredoc applies the backslash rules of an unquoted heredoc body:
// like double quotes, but a double quote is not escapable.
func unescapeHeredoc(s string) string { return unescapeIn(s, "$`\\") }

// unescapeIn removes a backslash in front of a character in escapable, and a
// backslash-newline pair altogether. Any other backslash is kept.
func unescapeIn(s, escapable string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch {
			case s[i+1] == '\n':
				i++
				continue
			case strings.IndexByte(escapable, s[i+1]) >= 0:
				i++
			}
		}
		out.WriteByte(s[i])
	}
	return out.String()
}
