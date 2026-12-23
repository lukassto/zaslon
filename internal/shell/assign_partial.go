package shell

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// unresolvedAssign is the text of an assignment whose value is not fully
// known: the value as written, with every part that is known filled in, so a
// rule on assignments sees PATH=/tmp/x:$PATH for P=/tmp/x; PATH=$P:$PATH. It
// also reports whether an expansion stays unknown that is neither the old
// value of the variable itself nor one of the variables the policy reads by
// their name (assign.known_vars): a value that starts with, or holds, such an
// entry cannot be judged.
func (b *builder) unresolvedAssign(a *syntax.Assign, name string, sc *scope) (string, bool) {
	if a.Value == nil || a.Array != nil || a.Index != nil {
		return b.wordSrc(a), true
	}
	var out strings.Builder
	unknown := b.partialParts(&out, a.Value.Parts, name, sc, false)
	return name + "=" + out.String(), unknown
}

// partialParts writes the parts of a word and reports whether one of them is an
// expansion that stays unknown.
func (b *builder) partialParts(out *strings.Builder, parts []syntax.WordPart, name string, sc *scope, quoted bool) bool {
	unknown := false
	for _, p := range parts {
		switch p := p.(type) {
		case *syntax.Lit, *syntax.SglQuoted:
			out.WriteString(b.wordSrc(p))
		case *syntax.DblQuoted:
			if p.Dollar {
				out.WriteString(b.wordSrc(p))
				continue
			}
			out.WriteByte('"')
			unknown = b.partialParts(out, p.Parts, name, sc, true) || unknown
			out.WriteByte('"')
		default:
			unknown = b.partialPart(out, p, name, sc, quoted) || unknown
		}
	}
	return unknown
}

// partialPart writes one expansion: its value when known, else as written.
func (b *builder) partialPart(out *strings.Builder, p syntax.WordPart, name string, sc *scope, quoted bool) bool {
	var segs []seg
	if b.segment(&segs, p, sc, quoted) {
		for _, s := range segs {
			out.WriteString(s.s)
		}
		return false
	}
	out.WriteString(b.wordSrc(p))
	return !b.expectedExpansion(p, name)
}

// expectedExpansion reports a plain reference to the variable itself or to a
// variable of assign.known_vars.
func (b *builder) expectedExpansion(p syntax.WordPart, name string) bool {
	pe, ok := p.(*syntax.ParamExp)
	if !ok || !plainParam(pe) || !plainName(pe) {
		return false
	}
	return pe.Param.Value == name || b.cfg.cmds.knownAssignVars[pe.Param.Value]
}
