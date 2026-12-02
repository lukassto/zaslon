package shell

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// heredocBody returns the text of a heredoc. With a quoted delimiter the body
// is literal. Otherwise bash expands it, so unresolved parts stay as written
// and the body is reported as dynamic.
func (b *builder) heredocBody(r *syntax.Redirect, sc *scope) (string, bool) {
	if r.Hdoc == nil {
		return "", false
	}
	quoted := quotedDelimiter(r.Word)
	var out strings.Builder
	dynamic := false
	for _, p := range r.Hdoc.Parts {
		text, ok := b.heredocPart(p, quoted, sc)
		out.WriteString(text)
		dynamic = dynamic || !ok
	}
	body := out.String()
	if r.Op == syntax.DashHdoc {
		body = stripLeadingTabs(body)
	}
	b.spend(len(body))
	return body, dynamic
}

// quotedDelimiter reports whether the heredoc delimiter is quoted or escaped
// in any way, which makes the body literal.
func quotedDelimiter(w *syntax.Word) bool {
	for _, p := range w.Parts {
		if l, ok := p.(*syntax.Lit); !ok || strings.Contains(l.Value, `\`) {
			return true
		}
	}
	return false
}

// heredocPart returns the text of one part of a body and whether it was fully
// resolved.
func (b *builder) heredocPart(p syntax.WordPart, quoted bool, sc *scope) (string, bool) {
	l, isLit := p.(*syntax.Lit)
	switch {
	case isLit && quoted:
		return l.Value, true
	case isLit:
		return unescapeHeredoc(l.Value), true
	case quoted:
		return b.wordSrc(p), true
	}
	var segs []seg
	if !b.segments(&segs, []syntax.WordPart{p}, sc, true) {
		return b.wordSrc(p), false
	}
	var out strings.Builder
	for _, s := range segs {
		out.WriteString(s.s)
	}
	return out.String(), true
}

// stripLeadingTabs implements <<-, which removes the tabs in front of every
// line.
func stripLeadingTabs(body string) string {
	lines := strings.Split(body, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimLeft(l, "\t")
	}
	return strings.Join(lines, "\n")
}
