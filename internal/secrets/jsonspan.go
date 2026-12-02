package secrets

import "strings"

// jsonStringEnd returns the offset just past the string whose opening quote is
// at text[i], or len(text) when it is unterminated.
func jsonStringEnd(text string, i int) int {
	for j := i + 1; j < len(text); j++ {
		switch text[j] {
		case '\\':
			j++
		case '"':
			return j + 1
		}
	}
	return len(text)
}

// jsonValueSpan returns the span of the value starting at text[i] (after any
// whitespace). For a string the span is the inside of the quotes. Composite
// values are balanced with string awareness and bounded by the configured
// maximum.
func (s *structural) jsonValueSpan(text string, i int) (start, end int, ok bool) {
	i = skipSpace(text, i)
	if i >= len(text) {
		return 0, 0, false
	}
	switch text[i] {
	case '"':
		e := jsonStringEnd(text, i)
		if e > i+1 && text[e-1] == '"' {
			return i + 1, e - 1, true
		}
		return i + 1, e, true
	case '{', '[':
		return i, s.compositeEnd(text, i), true
	}
	j := i
	for j < len(text) && !strings.ContainsRune(",}] \t\r\n", rune(text[j])) {
		j++
	}
	return i, j, j > i
}

// compositeEnd returns the end of the object or array that starts at text[i],
// or the scan limit when it does not close in time.
func (s *structural) compositeEnd(text string, i int) int {
	depth := 0
	limit := min(len(text), i+s.p.JSON.MaxValue)
	for j := i; j < limit; j++ {
		switch text[j] {
		case '"':
			j = jsonStringEnd(text, j) - 1
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth == 0 {
				return j + 1
			}
		}
	}
	return limit
}
