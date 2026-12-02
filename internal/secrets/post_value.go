package secrets

import (
	"encoding/base64"
	"strings"
)

// basicAuth accepts only base64 that decodes to user:password.
func (p *posts) basicAuth(text string, _ []int, s, e int) (int, int, bool) {
	raw := strings.TrimRight(text[s:e], "=")
	dec, err := base64.StdEncoding.DecodeString(raw + strings.Repeat("=", (4-len(raw)%4)%4))
	if err != nil || !strings.Contains(string(dec), ":") {
		return 0, 0, false
	}
	return s, e, true
}

// urlPassword rejects placeholder passwords in URLs.
func (p *posts) urlPassword(text string, _ []int, s, e int) (int, int, bool) {
	v := text[s:e]
	lower := strings.ToLower(v)
	if p.cls.words[lower] || allSame(v) || strings.IndexByte(p.params.URLPasswordFirst, v[0]) >= 0 {
		return 0, 0, false
	}
	for _, part := range p.params.URLPasswordParts {
		if strings.Contains(lower, part) {
			return 0, 0, false
		}
	}
	return s, e, true
}

// valueSpan is the span of the value of an assignment and whether it was quoted.
type valueSpan struct {
	start, end int
	quoted     bool
}

// valueGroup returns the span of whichever value alternative took part in the
// match, given the first group index of the three (double, single, bare).
func valueGroup(loc []int, first int) (valueSpan, bool) {
	for g := first; g < first+3 && 2*g+1 < len(loc); g++ {
		if loc[2*g] >= 0 {
			return valueSpan{loc[2*g], loc[2*g+1], g < first+2}, true
		}
	}
	return valueSpan{}, false
}

// assignment applies the name and value heuristics to `name = value`.
func (p *posts) assignment(text string, loc []int, _, _ int) (int, int, bool) {
	name := text[p.nameStart(text, loc[2]):loc[3]]
	v, ok := valueGroup(loc, 2)
	if !ok || p.isReferenceLike(text, name, v.start, v.end, v.quoted) {
		return 0, 0, false
	}
	if p.cls.plausible(p.cls.classify(name), text[v.start:v.end], v.quoted, false) {
		return v.start, v.end, true
	}
	return 0, 0, false
}

// isReferenceLike spots values that are not data: a call such as
// getToken(ctx), a table that maps a name to its own text, or a variable named
// like a credential.
func (p *posts) isReferenceLike(text, name string, s, e int, quoted bool) bool {
	if !quoted && e < len(text) && text[e] == '(' {
		return true
	}
	if strings.EqualFold(text[s:e], name) {
		return true
	}
	if quoted {
		return false
	}
	lower := strings.ToLower(text[s:e])
	for _, w := range p.params.CredentialWords {
		if strings.Contains(lower, w) {
			return true
		}
	}
	return false
}

// nameValuePair handles `name: X` followed by `value: Y`.
func (p *posts) nameValuePair(text string, loc []int, _, _ int) (int, int, bool) {
	v, ok := valueGroup(loc, 2)
	if !ok {
		return 0, 0, false
	}
	if p.cls.plausible(p.cls.classify(text[loc[2]:loc[3]]), text[v.start:v.end], v.quoted, true) {
		return v.start, v.end, true
	}
	return 0, 0, false
}

// flag handles --password VALUE and --token=VALUE.
func (p *posts) flag(text string, loc []int, _, _ int) (int, int, bool) {
	s, e := loc[4], loc[5]
	v := text[s:e]
	quoted := false
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		s, e, v, quoted = s+1, e-1, v[1:len(v)-1], true
	}
	if p.cls.plausible(p.cls.classify(text[loc[2]:loc[3]]), v, quoted, true) {
		return s, e, true
	}
	return 0, 0, false
}

// nameStart returns the start of the identifier that contains text[i], limited
// to the configured lead before i.
func (p *posts) nameStart(text string, i int) int {
	lo := max(0, i-p.params.MaxNameLead)
	for i > lo {
		c := text[i-1]
		if !isAlnum(c) && c != '_' && c != '.' && c != '-' {
			break
		}
		i--
	}
	return i
}
