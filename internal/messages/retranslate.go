package messages

import (
	"regexp"
	"sort"
	"strings"
)

// minLiteral is the least fixed text a template needs before text may be
// matched against it. A template that is mostly a placeholder would claim
// sentences that it did not produce.
const minLiteral = 12

// matcher recognises the text that one English template produces.
type matcher struct {
	key    string
	re     *regexp.Regexp
	names  []string
	weight int
}

// build turns an English template into a matcher, or nil when the template
// cannot be recognised safely: too little fixed text, or two placeholders side
// by side, which would make the split of their values a guess.
func build(key, tmpl string) *matcher {
	idx := placeholderRe.FindAllStringSubmatchIndex(tmpl, -1)
	var b strings.Builder
	b.WriteString("(?s)^")
	m := &matcher{key: key}
	last := 0
	for _, loc := range idx {
		lit := tmpl[last:loc[0]]
		if lit == "" && last != 0 {
			return nil
		}
		b.WriteString(regexp.QuoteMeta(lit))
		b.WriteString("(.+?)")
		m.names = append(m.names, tmpl[loc[2]:loc[3]])
		m.weight += len(lit)
		last = loc[1]
	}
	tail := tmpl[last:]
	b.WriteString(regexp.QuoteMeta(tail))
	b.WriteString("$")
	m.weight += len(tail)
	if m.weight < minLiteral {
		return nil
	}
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil
	}
	m.re = re
	return m
}

// matchers returns the matchers of the keys that carry one of the prefixes and
// that the language translates, the one with the most fixed text first.
func (l *localized) matchers(prefixes []string) []*matcher {
	id := l.tag + "|" + strings.Join(prefixes, "|")
	if v, ok := l.c.loc.matches.Load(id); ok {
		return v.([]*matcher)
	}
	var out []*matcher
	for key := range l.table {
		if !hasAnyPrefix(key, prefixes) {
			continue
		}
		if tmpl, ok := l.c.templates[key]; ok {
			if m := build(key, tmpl); m != nil {
				out = append(out, m)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].weight != out[j].weight {
			return out[i].weight > out[j].weight
		}
		return out[i].key < out[j].key
	})
	l.c.loc.matches.Store(id, out)
	return out
}

func hasAnyPrefix(key string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return false
}

// Retranslate implements Retranslator.
func (l *localized) Retranslate(text string, prefixes ...string) string {
	for _, m := range l.matchers(prefixes) {
		sub := m.re.FindStringSubmatch(text)
		if sub == nil {
			continue
		}
		kv := make([]string, 0, 2*len(m.names))
		for i, name := range m.names {
			kv = append(kv, name, sub[i+1])
		}
		return l.Text(m.key, kv...)
	}
	return text
}
