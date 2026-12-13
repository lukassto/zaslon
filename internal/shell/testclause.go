package shell

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// hidesSubstitution reports whether text looks like an array subscript that
// holds a command substitution. Arithmetic evaluation of the subscript runs
// the substitution although it sits inside single quotes.
func hidesSubstitution(text string) bool {
	return strings.Contains(text, "[") && (strings.Contains(text, "$(") || strings.Contains(text, "`"))
}

// testSubscripts records a command for a [[ ]] test whose quoted operand hides
// a command substitution in an array subscript: [[ -v 'a[$(id)]' ]] runs id.
func (b *builder) testSubscripts(cl *syntax.TestClause, c ctx) {
	hidden := false
	syntax.Walk(cl, func(n syntax.Node) bool {
		if q, ok := n.(*syntax.SglQuoted); ok && hidesSubstitution(q.Value) {
			hidden = true
		}
		return !hidden
	})
	if !hidden {
		return
	}
	b.note(noteTestSubscript)
	b.addCommand(Command{Name: "[[", Path: "[[", Dynamic: true, Wrappers: chainCopy(c.chain), WrapperOpts: optsCopy(c.wopts), Raw: b.raw(b.wordSrc(cl))}, c)
}
