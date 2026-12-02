package ctxfacts

import "strings"

// globAny reports whether s matches one of the patterns. A star matches any
// run of characters, slashes included, and case does not matter, because
// branch, context and profile names are written freely.
func globAny(patterns []string, s string) bool {
	s = strings.ToLower(s)
	for _, p := range patterns {
		if glob(strings.ToLower(p), s) {
			return true
		}
	}
	return false
}

func glob(p, s string) bool {
	star, mark := -1, 0
	i, j := 0, 0
	for j < len(s) {
		switch {
		case i < len(p) && p[i] == '*':
			star, mark = i, j
			i++
		case i < len(p) && p[i] == s[j]:
			i++
			j++
		case star >= 0:
			mark++
			i, j = star+1, mark
		default:
			return false
		}
	}
	for i < len(p) && p[i] == '*' {
		i++
	}
	return i == len(p)
}
