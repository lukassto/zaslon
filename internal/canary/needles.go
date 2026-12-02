package canary

// needleSet collects distinct needles and the tags each one stands for.
type needleSet struct {
	index   map[string]int
	needles []string
	tags    [][]tag
}

// add links a needle to a canary and encoding. A needle that two encodings
// share, such as the plain and the hex form of a short anchor, is reported
// under the first encoding in the configuration only.
func (s *needleSet) add(needle string, t tag) {
	id, ok := s.index[needle]
	if !ok {
		id = len(s.needles)
		s.index[needle] = id
		s.needles = append(s.needles, needle)
		s.tags = append(s.tags, nil)
	}
	for _, old := range s.tags[id] {
		if old.canary == t.canary {
			return
		}
	}
	s.tags[id] = append(s.tags[id], t)
}

// usable drops needles too short to be distinctive.
func usable(needles []string, minLength int) []string {
	out := needles[:0:0]
	for _, n := range needles {
		if len(n) >= minLength {
			out = append(out, n)
		}
	}
	return out
}
