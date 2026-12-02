package secrets

import "math"

// shannon returns the Shannon entropy of s in bits per byte.
func shannon(s string) float64 {
	if s == "" {
		return 0
	}
	var counts [256]int
	for i := 0; i < len(s); i++ {
		counts[s[i]]++
	}
	n := float64(len(s))
	var h float64
	for _, c := range counts {
		if c == 0 {
			continue
		}
		p := float64(c) / n
		h -= p * math.Log2(p)
	}
	return h
}

// asciiLower lower-cases ASCII letters only. strings.ToLower may change the
// byte length of text with unusual Unicode, which would shift every offset;
// credentials are ASCII, so folding ASCII is all the prefilter needs.
func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'A' && c <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if c := b[j]; c >= 'A' && c <= 'Z' {
					b[j] = c + 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

func allSame(v string) bool {
	for i := 1; i < len(v); i++ {
		if v[i] != v[0] {
			return false
		}
	}
	return true
}

func isAlnum(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

// isJSONSpace reports the four whitespace bytes JSON allows between tokens.
func isJSONSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// skipSpace returns the first index at or after i that is not JSON whitespace.
func skipSpace(text string, i int) int {
	for i < len(text) && isJSONSpace(text[i]) {
		i++
	}
	return i
}

// isNameByte reports whether c may appear in a variable name; digits may not
// start one.
func isNameByte(c byte, first bool) bool {
	if c == '_' || isLetter(c) {
		return true
	}
	return !first && c >= '0' && c <= '9'
}

func isUpperName(name string) bool {
	for i := 0; i < len(name); i++ {
		if c := name[i]; c >= 'a' && c <= 'z' {
			return false
		}
	}
	return true
}

// tokenAlphabet reports whether v consists only of base64, base64url and hex
// characters, which excludes paths, URLs, lists and sentences.
func tokenAlphabet(v string) bool {
	for i := 0; i < len(v); i++ {
		c := v[i]
		if !isAlnum(c) && c != '+' && c != '/' && c != '=' && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

// classes counts ASCII letters (with underscore and dot) and everything else.
func classes(v string) (letters, others int) {
	for i := 0; i < len(v); i++ {
		if c := v[i]; isLetter(c) || c == '_' || c == '.' {
			letters++
		} else {
			others++
		}
	}
	return letters, others
}

// looksLikeIdentifier reports whether v is a plain identifier or a dotted path
// of identifiers: letters, digits, underscores and dots, starting with a letter.
func looksLikeIdentifier(v string) bool {
	for i := 0; i < len(v); i++ {
		c := v[i]
		letter := isLetter(c) || c == '_'
		if !letter && (c < '0' || c > '9') && c != '.' {
			return false
		}
		if i == 0 && !letter {
			return false
		}
	}
	return true
}
