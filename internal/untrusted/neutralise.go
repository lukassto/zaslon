package untrusted

import "strings"

// Neutralise returns text with every hidden and bidirectional character
// replaced by a visible escape such as [U+202E], and how many it replaced.
// Text shown to an agent should go through it, because those characters can
// carry instructions that no human reviewer sees. Invalid UTF-8 and everything
// else stay as they are.
func (s *Scanner) Neutralise(text string) (string, int) {
	if !hasNonASCII(text) {
		return text, 0
	}
	lines := strings.Split(text, "\n")
	total := 0
	for i, line := range lines {
		ms := s.inv.marks(line)
		if len(ms) == 0 {
			continue
		}
		var b strings.Builder
		prev := 0
		for _, m := range ms {
			b.WriteString(line[prev:m.pos])
			b.WriteString(s.esc.prefix + hex4(m.r) + s.esc.suffix)
			prev = m.pos + m.size
		}
		b.WriteString(line[prev:])
		lines[i] = b.String()
		total += len(ms)
	}
	if total == 0 {
		return text, 0
	}
	return strings.Join(lines, "\n"), total
}

func hasNonASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= asciiLimit {
			return true
		}
	}
	return false
}
