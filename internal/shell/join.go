package shell

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// joinWord resolves a word the way an assignment value or redirect target is
// resolved: no field splitting and no globbing. It reports false when the
// value is unknown.
func (b *builder) joinWord(w *syntax.Word, sc *scope) (string, bool) {
	if w == nil {
		return "", true
	}
	var segs []seg
	if !b.segments(&segs, w.Parts, sc, false) {
		return "", false
	}
	var out strings.Builder
	for _, s := range segs {
		out.WriteString(s.s)
		if out.Len() > b.lim.MaxValueLen {
			b.note(noteValueTooLong)
			return "", false
		}
	}
	b.spend(out.Len())
	return out.String(), true
}

// hasGlob reports whether an unquoted part of the word contains a glob
// character, which makes a redirect target depend on the file system.
func hasGlob(w *syntax.Word) bool {
	for _, p := range w.Parts {
		switch p := p.(type) {
		case *syntax.Lit:
			if _, g := unescapeBare(p.Value); g {
				return true
			}
		case *syntax.ExtGlob:
			return true
		}
	}
	return false
}
