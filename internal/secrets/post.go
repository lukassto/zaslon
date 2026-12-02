package secrets

import (
	"fmt"
	"strings"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// postFunc inspects a candidate in Go, where RE2 has no lookaround. It
// receives the text, the submatch indexes and the secret span chosen by the
// engine, and returns the span to redact or false.
type postFunc func(text string, loc []int, start, end int) (int, int, bool)

// posts holds the candidate checks that rules name in their data. The tables
// they consult come from names.yml.
type posts struct {
	cls    *classifier
	params spec.PostParams
	digits string
	byName map[string]postFunc
}

func newPosts(cls *classifier, n *spec.Names) *posts {
	p := &posts{cls: cls, params: n.Post, digits: n.Values.Digits}
	p.byName = map[string]postFunc{
		"header-value":    p.headerValue,
		"cookie":          p.cookie,
		"require-digit":   p.requireDigit,
		"basic-auth":      p.basicAuth,
		"url-password":    p.urlPassword,
		"npmrc":           p.npmrc,
		"not-reference":   p.notReference,
		"flag":            p.flag,
		"assignment":      p.assignment,
		"name-value-pair": p.nameValuePair,
	}
	return p
}

// lookup returns the check of the given name, or an error for an unknown one.
func (p *posts) lookup(name string) (postFunc, error) {
	if name == "" {
		return nil, nil //nolint:nilnil // No check named: the rule has none.
	}
	f, ok := p.byName[name]
	if !ok {
		return nil, fmt.Errorf("unknown post check %q", name)
	}
	return f, nil
}

// headerValue rejects scheme words that matched as the value itself.
func (p *posts) headerValue(text string, _ []int, s, e int) (int, int, bool) {
	lower := strings.ToLower(text[s:e])
	for _, w := range p.params.SchemeWords {
		if lower == w {
			return 0, 0, false
		}
	}
	return p.notReference(text, nil, s, e)
}

// notReference rejects values that name a variable instead of holding the
// credential: ${NPM_TOKEN}, $TOKEN, %TOKEN%, <your token>.
func (p *posts) notReference(text string, _ []int, s, e int) (int, int, bool) {
	if strings.IndexByte(p.params.ReferenceFirst, text[s]) >= 0 || allSame(text[s:e]) {
		return 0, 0, false
	}
	return s, e, true
}

// npmrc rejects a match that starts in the middle of a word, such as the _AUTH
// of IP_IPSEC_LOCAL_AUTH = 0x1b in a constant table.
func (p *posts) npmrc(text string, loc []int, s, e int) (int, int, bool) {
	if loc[0] > 0 && isNameByte(text[loc[0]-1], false) {
		return 0, 0, false
	}
	return p.notReference(text, nil, s, e)
}

// cookie requires a name=value pair so prose after "Cookie:" is left alone.
func (p *posts) cookie(text string, _ []int, s, e int) (int, int, bool) {
	if !strings.Contains(text[s:e], p.params.CookieMarker) {
		return 0, 0, false
	}
	return s, e, true
}

// requireDigit rejects letter-only candidates, which are words, not tokens.
func (p *posts) requireDigit(text string, _ []int, s, e int) (int, int, bool) {
	if strings.ContainsAny(text[s:e], p.digits) {
		return s, e, true
	}
	return 0, 0, false
}
