package secrets

import "strings"

// yamlLine returns the line starting at pos, without a trailing carriage
// return, and the start of the next one.
func yamlLine(text string, pos, hi int) (line string, next int) {
	n := strings.IndexByte(text[pos:hi], '\n')
	if n < 0 {
		n = hi - pos
	}
	return strings.TrimRight(text[pos:pos+n], "\r"), pos + n + 1
}

// scanYAMLData walks the lines of one YAML document and redacts the values
// below data: and stringData:, including block scalars.
func (s *structural) scanYAMLData(re structuralRegexes, text string, lo, hi int, out []hit) []hit {
	pos := lo
	for pos < hi {
		line, next := yamlLine(text, pos, hi)
		m := re.yamlMapKey.FindStringSubmatch(line)
		if m == nil {
			pos = next
			continue
		}
		pos, out = s.scanDataBlock(re, text, next, hi, len(m[1]), out)
	}
	return out
}

// scanDataBlock redacts the entries indented deeper than baseIndent, starting
// after the data: line, and returns the position of the first line outside.
func (s *structural) scanDataBlock(re structuralRegexes, text string, pos, hi, baseIndent int, out []hit) (int, []hit) {
	blockIndent := -1 // Indent of the entry whose block scalar is being read.
	for pos < hi {
		l, next := yamlLine(text, pos, hi)
		if strings.TrimSpace(l) == "" {
			pos = next
			continue
		}
		indent := len(l) - len(strings.TrimLeft(l, " \t"))
		if indent <= baseIndent {
			break
		}
		if blockIndent >= 0 && indent > blockIndent {
			out = append(out, s.hit(s.ids.KubernetesSecretData, pos+indent, pos+len(l), s.prios.Specific))
			pos = next
			continue
		}
		var h *hit
		h, blockIndent = s.yamlEntry(re, l, pos, indent)
		if h != nil {
			out = append(out, *h)
		}
		pos = next
	}
	return pos, out
}

// yamlEntry handles one `key: value` line below data:. It returns the hit for
// an inline value, or the indent of the entry when it opens a block scalar.
func (s *structural) yamlEntry(re structuralRegexes, l string, pos, indent int) (*hit, int) {
	em := re.yamlEntry.FindStringSubmatchIndex(l)
	if em == nil {
		return nil, -1
	}
	raw := l[em[4]:em[5]]
	value := strings.TrimSpace(raw)
	if isBlockScalar(value) {
		return nil, indent
	}
	vs := pos + em[4] + (len(raw) - len(strings.TrimLeft(raw, " \t")))
	vs, ve, ok := inlineValueSpan(value, vs)
	if !ok {
		return nil, -1
	}
	h := s.hit(s.ids.KubernetesSecretData, vs, ve, s.prios.Specific)
	return &h, -1
}

// inlineValueSpan returns the span of an inline YAML value that starts at
// offset vs, without its quotes, or false for empty values, templates and
// comments.
func inlineValueSpan(value string, vs int) (start, end int, ok bool) {
	if value == "" || value == `""` || value == "''" || strings.HasPrefix(value, "{{") || strings.HasPrefix(value, "#") {
		return 0, 0, false
	}
	ve := vs + len(value)
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		vs++
		ve--
	}
	return vs, ve, ve > vs
}

func isBlockScalar(v string) bool {
	return v == "|" || v == ">" || strings.HasPrefix(v, "|-") || strings.HasPrefix(v, ">-") ||
		strings.HasPrefix(v, "|+") || strings.HasPrefix(v, ">+")
}
