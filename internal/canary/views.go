package canary

// Views are the copies of a text that Match searches. The text itself always
// comes first.
const (
	// ViewText is the text as given.
	ViewText = "text"
	// ViewSplit is the text with whitespace and quotes removed, which joins a
	// value that a shell, a line wrap or string concatenation cut into pieces.
	ViewSplit = "split"
	// ViewPercent is the text with percent escapes decoded.
	ViewPercent = "percent"
	// ViewPercentSplit is both transformations.
	ViewPercentSplit = "percent-split"
)

type view struct {
	name string
	text string
}

// views builds the configured copies of text. A copy that equals the text it
// came from is skipped, because searching it again would find nothing new.
func (m *Matcher) views(text string) []view {
	out := []view{{ViewText, text}}
	split, decoded := m.hasView(ViewSplit), m.hasView(ViewPercent)
	if split {
		if s, changed := m.strip.apply(text); changed {
			out = append(out, view{ViewSplit, s})
		}
	}
	if decoded {
		d, changed := percentDecode(text)
		if !changed {
			return out
		}
		out = append(out, view{ViewPercent, d})
		if split {
			if s, ch := m.strip.apply(d); ch {
				out = append(out, view{ViewPercentSplit, s})
			}
		}
	}
	return out
}

func (m *Matcher) hasView(name string) bool {
	for _, v := range m.viewNames {
		if v == name {
			return true
		}
	}
	return false
}

// percentDecode decodes %XX escapes. An invalid escape stays as it is. It
// reports whether anything was decoded.
func percentDecode(s string) (string, bool) {
	first := -1
	for i := range len(s) {
		if _, ok := escapeAt(s, i); ok {
			first = i
			break
		}
	}
	if first < 0 {
		return s, false
	}
	out := make([]byte, 0, len(s))
	out = append(out, s[:first]...)
	for i := first; i < len(s); i++ {
		if b, ok := escapeAt(s, i); ok {
			out = append(out, b)
			i += 2
			continue
		}
		out = append(out, s[i])
	}
	return string(out), true
}

// escapeAt decodes a valid %XX escape at i.
func escapeAt(s string, i int) (byte, bool) {
	if s[i] != '%' || i+2 >= len(s) {
		return 0, false
	}
	hi, ok1 := unhex(s[i+1])
	lo, ok2 := unhex(s[i+2])
	return hi<<4 | lo, ok1 && ok2
}

func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}
