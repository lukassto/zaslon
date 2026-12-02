package secrets

import "strings"

// scanPEM finds private key blocks. It is not a regex rule because the block
// spans many lines, may be truncated by a tool's output limit (in which case
// everything that still looks like key material after the BEGIN line is
// redacted), and may arrive JSON-escaped with literal backslash-n separators.
func (s *structural) scanPEM(text string, out []hit) []hit {
	begin := s.p.PEM.Begin
	i := 0
	for {
		rel := strings.Index(text[i:], begin)
		if rel < 0 {
			return out
		}
		start := i + rel
		hdrEnd, ok := s.pemHeaderEnd(text, start+len(begin))
		if !ok {
			i = start + len(begin)
			continue
		}
		end, ok := s.pemBodyEnd(text, hdrEnd)
		if !ok {
			i = hdrEnd
			continue
		}
		out = append(out, s.hit(s.ids.PrivateKey, start, end, s.prios.Specific))
		i = end
	}
}

// pemHeaderEnd checks that a BEGIN marker names a private key and returns the
// offset just past its closing dashes. from points after the BEGIN marker.
func (s *structural) pemHeaderEnd(text string, from int) (int, bool) {
	dashes := s.p.PEM.Dashes
	limit := min(len(text), from+s.p.PEM.LabelScan)
	closeAt := strings.Index(text[from:limit], dashes)
	if closeAt < 0 {
		return 0, false
	}
	label := strings.ToUpper(text[from : from+closeAt])
	for _, suffix := range s.p.PEM.LabelSuffixes {
		if strings.HasSuffix(label, suffix) {
			return from + closeAt + len(dashes), true
		}
	}
	return 0, false
}

// pemBodyEnd walks the lines after a header and returns the end of the block:
// the end of the END marker, or the end of the last line of key material when
// the output was cut off.
func (s *structural) pemBodyEnd(text string, pos int) (int, bool) {
	end := pos
	body := 0
	for pos <= len(text) {
		lineEnd, next := splitLine(text, pos)
		trimmed := strings.TrimRight(text[pos:lineEnd], " \t")
		switch {
		case strings.HasPrefix(strings.TrimLeft(trimmed, " \t"), s.p.PEM.End):
			return s.pemEndMarker(text[pos:lineEnd], pos, trimmed, body)
		case trimmed == "", s.isPEMHeaderLine(trimmed):
			// Blank separators and RFC 1421 headers (Proc-Type, DEK-Info).
		case isBase64Line(trimmed):
			body += len(trimmed)
			end = pos + len(trimmed)
		default:
			return end, body >= s.p.PEM.MinBody
		}
		if next > len(text) || next == pos {
			break
		}
		pos = next
	}
	return end, body >= s.p.PEM.MinBody
}

// pemEndMarker returns the end offset of the block closed by the END line.
func (s *structural) pemEndMarker(line string, pos int, trimmed string, body int) (int, bool) {
	if body < s.p.PEM.MinBody {
		return 0, false
	}
	endTag, dashes := s.p.PEM.End, s.p.PEM.Dashes
	lead := len(line) - len(strings.TrimLeft(line, " \t"))
	rest := line[lead+len(endTag):]
	if c := strings.Index(rest, dashes); c >= 0 {
		return pos + lead + len(endTag) + c + len(dashes), true
	}
	return pos + len(trimmed), true
}

// splitLine returns the end of the line starting at pos and the start of the
// next one. A line ends at a newline, a carriage return or the two-character
// text \n or \r that JSON and shell output use for them.
func splitLine(text string, pos int) (lineEnd, next int) {
	for j := pos; j < len(text); j++ {
		switch text[j] {
		case '\n':
			return j, j + 1
		case '\r':
			if j+1 < len(text) && text[j+1] == '\n' {
				return j, j + 2
			}
			return j, j + 1
		case '\\':
			if j+1 < len(text) && (text[j+1] == 'n' || text[j+1] == 'r') {
				return j, j + 2
			}
		}
	}
	return len(text), len(text) + 1
}

func (s *structural) isPEMHeaderLine(line string) bool {
	i := strings.Index(line, ": ")
	if i <= 0 || i > s.p.PEM.HeaderNameMax {
		return false
	}
	for j := 0; j < i; j++ {
		if c := line[j]; c != '-' && !isLetter(c) {
			return false
		}
	}
	return true
}

func isBase64Line(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; !isAlnum(c) && c != '+' && c != '/' && c != '=' {
			return false
		}
	}
	return s != ""
}
