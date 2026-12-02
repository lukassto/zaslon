package shell

import "mvdan.cc/sh/v3/syntax"

// wordSrc returns the source text of a node, or a placeholder when the
// offsets do not fit the source. Offsets inside backquotes and heredocs are
// the parser's business, and a wrong offset must never panic.
func (b *builder) wordSrc(n syntax.Node) string {
	s, e := int(n.Pos().Offset()), int(n.End().Offset())
	if s < 0 || e > len(b.src) || s > e {
		return "<dynamic>"
	}
	return b.src[s:e]
}

// spend charges n bytes of resolved text against the global work budget.
func (b *builder) spend(n int) {
	b.work += n + 1
	if b.work > b.lim.MaxWork {
		b.abort(noteWorkBudget)
	}
}
