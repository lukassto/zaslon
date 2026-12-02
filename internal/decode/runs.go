package decode

import "unicode"

// byteSet is a lookup table over bytes.
type byteSet [256]bool

func newByteSet(chars string) byteSet {
	var s byteSet
	for i := 0; i < len(chars); i++ {
		s[chars[i]] = true
	}
	return s
}

// runs calls emit with the bounds of every maximal run of at least minLen bytes
// that are in set (or, with invert, not in set), extended over up to two
// following bytes of the trail set (the base64 padding). It is a hand written
// scan because the same job as a regular expression costs several times more
// on large output.
func runs(text string, set byteSet, invert bool, minLen int, trail byteSet, emit func(start, end int) bool) {
	for i := 0; i < len(text); {
		if set[text[i]] == invert {
			i++
			continue
		}
		j := i
		for j < len(text) && set[text[j]] != invert {
			j++
		}
		end := j
		for end < len(text) && end-j < 2 && trail[text[end]] {
			end++
		}
		if j-i >= minLen && !emit(i, end) {
			return
		}
		i = end
	}
}

// space is the set of blanks that end a word for the reverse decoder.
func space() byteSet {
	var s byteSet
	for c := 0; c <= unicode.MaxASCII; c++ {
		if c == ' ' || c >= '\t' && c <= '\r' {
			s[c] = true
		}
	}
	return s
}

func hasNonASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] > unicode.MaxASCII {
			return true
		}
	}
	return false
}
