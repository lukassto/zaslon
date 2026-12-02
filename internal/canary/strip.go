package canary

// stripper removes a set of ASCII bytes from a text.
type stripper struct {
	drop [256]bool
}

func newStripper(chars string) *stripper {
	s := &stripper{}
	for i := range len(chars) {
		s.drop[chars[i]] = true
	}
	return s
}

// apply returns text without the dropped bytes, and the text itself when
// there is nothing to drop, so the caller can skip a second scan.
func (s *stripper) apply(text string) (string, bool) {
	first := -1
	for i := range len(text) {
		if s.drop[text[i]] {
			first = i
			break
		}
	}
	if first < 0 {
		return text, false
	}
	out := make([]byte, 0, len(text))
	out = append(out, text[:first]...)
	for i := first; i < len(text); i++ {
		if !s.drop[text[i]] {
			out = append(out, text[i])
		}
	}
	return string(out), true
}
