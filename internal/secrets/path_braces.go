package secrets

import "strings"

// expandBraces expands {a,b} alternatives, bounded so a hostile string cannot
// explode. Anything beyond the bound is left unexpanded as one literal.
func (m *pathMatcher) expandBraces(p string) []string {
	limit := m.p.MaxBraceAlternatives
	open := strings.IndexByte(p, '{')
	if open < 0 {
		return []string{p}
	}
	end := strings.IndexByte(p[open:], '}')
	if end < 0 {
		return []string{p}
	}
	end += open
	alts := strings.Split(p[open+1:end], ",")
	if len(alts) < 2 || len(alts) > limit {
		return []string{p}
	}
	var out []string
	for _, a := range alts {
		for _, rest := range m.expandBraces(p[end+1:]) {
			out = append(out, p[:open]+a+rest)
			if len(out) >= limit {
				return out
			}
		}
	}
	return out
}
