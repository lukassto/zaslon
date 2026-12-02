package canary

import "strings"

// walkPlaceholders calls fn for every {value_id} in tpl with its start and end
// offsets (end exclusive). Ids are lower case letters, digits and underscore.
func walkPlaceholders(tpl string, fn func(id string, start, end int)) {
	for i := 0; i < len(tpl); i++ {
		if tpl[i] != '{' {
			continue
		}
		j := i + 1
		for j < len(tpl) && isIDByte(tpl[j]) {
			j++
		}
		if j > i+1 && j < len(tpl) && tpl[j] == '}' {
			fn(tpl[i+1:j], i, j+1)
			i = j
		}
	}
}

func isIDByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_'
}

// placeholders returns the distinct value ids a template uses, in order of first use.
func placeholders(tpl string) []string {
	var out []string
	seen := map[string]bool{}
	walkPlaceholders(tpl, func(id string, _, _ int) {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	})
	return out
}

// render substitutes values into the template.
func render(tpl string, values map[string]string) string {
	var b strings.Builder
	last := 0
	walkPlaceholders(tpl, func(id string, start, end int) {
		b.WriteString(tpl[last:start])
		b.WriteString(values[id])
		last = end
	})
	b.WriteString(tpl[last:])
	return b.String()
}

// wrapLines inserts a newline every width characters. Width zero keeps one line.
func wrapLines(s string, width int) string {
	if width <= 0 || len(s) <= width {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i += width {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(s[i:min(i+width, len(s))])
	}
	return b.String()
}
