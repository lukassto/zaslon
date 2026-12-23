package shell

import "mvdan.cc/sh/v3/syntax"

// homeRoot is the text the analysis puts for the user's home directory. The
// policy reads it the same way as ~ in a path the line writes out.
const homeRoot = "~"

// homePrefixed returns the word with a leading $HOME or ${HOME} (also inside
// double quotes) replaced by the home root, so that S=$HOME/bin/tool gives the
// variable the value ~/bin/tool as S=~/bin/tool does. It reports false when
// the word does not start with the home variable, or when the line itself
// touched HOME: the value is then not the home directory of the user.
func (b *builder) homePrefixed(w *syntax.Word, sc *scope) (*syntax.Word, bool) {
	if w == nil || len(w.Parts) == 0 || b.homeTouched(sc) {
		return nil, false
	}
	switch first := w.Parts[0].(type) {
	case *syntax.ParamExp:
		if !isPlainHome(first) {
			return nil, false
		}
		return replaceFirst(w, &syntax.Lit{Value: homeRoot}), true
	case *syntax.DblQuoted:
		if len(first.Parts) == 0 {
			return nil, false
		}
		p, ok := first.Parts[0].(*syntax.ParamExp)
		if !ok || !isPlainHome(p) {
			return nil, false
		}
		q := *first
		q.Parts = append([]syntax.WordPart{&syntax.Lit{Value: homeRoot}}, first.Parts[1:]...)
		return replaceFirst(w, &q), true
	}
	return nil, false
}

// homeTouched reports whether the line assigned HOME in any way, or ran code
// that could.
func (b *builder) homeTouched(sc *scope) bool {
	return b.log.forgot || b.log.writes[homeName] > 0 || sc.lookup(homeName).kind != kindUnknown
}

const homeName = "HOME"

func isPlainHome(p *syntax.ParamExp) bool {
	return p.Param != nil && p.Param.Value == homeName && plainParam(p) && plainName(p)
}

func replaceFirst(w *syntax.Word, first syntax.WordPart) *syntax.Word {
	out := *w
	out.Parts = append([]syntax.WordPart{first}, w.Parts[1:]...)
	return &out
}
