package shell

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// run parses the source and walks its syntax tree.
func (b *builder) run(src string) {
	an := b.a
	if strings.TrimSpace(src) == "" {
		return
	}
	if len(src) > b.lim.MaxInput {
		b.note(noteInputTooLarge)
		an.Unparseable = true
		return
	}
	if hasObscuring(src) {
		an.Obscured = true
		b.note(noteObscuring)
	}
	file, err := newParser(true).Parse(strings.NewReader(src), "")
	if err != nil {
		b.note(noteSyntaxError)
		an.Unparseable = true
		return
	}
	an.Reason = extractReason(src, file, b.lim.MaxReason)
	rootScope := newScope(nil, false)
	rootScope.log = b.log
	root := ctx{pipe: -1, sc: rootScope}
	b.stmts(file.Stmts, root)
}

func newParser(comments bool) *syntax.Parser {
	return syntax.NewParser(syntax.Variant(syntax.LangBash), syntax.KeepComments(comments))
}

// analyzeString parses a string that the shell will run later (bash -c,
// eval, remote commands, heredoc scripts) and analyses it as part of the same
// result, in the context c with label appended to the wrapper chain when it is
// not empty. It reports false when the string was not analysed because of the
// depth cap, in which case the caller marks its command Dynamic. A string
// that does not parse makes the whole result Unparseable.
func (b *builder) analyzeString(code string, c ctx, label string) bool {
	if b.strDepth >= b.lim.MaxStringDepth {
		b.note(noteStringDepth)
		return false
	}
	b.parseBytes += len(code)
	if b.parseBytes > b.lim.MaxParseBytes {
		b.abort(noteStringBudget)
	}
	file, err := newParser(false).Parse(strings.NewReader(code), "")
	if err != nil {
		b.note(noteNestedSyntaxError)
		b.a.Unparseable = true
		return true
	}
	sub := *b
	sub.src = code
	sub.strDepth = b.strDepth + 1
	sub.visited = map[syntax.Node]bool{}
	inner := c
	if label != "" {
		inner.chain = appendChain(c.chain, label)
	}
	sub.stmts(file.Stmts, inner)
	return true
}

// appendChain returns chain plus label as a new slice.
func appendChain(chain []string, label string) []string {
	out := make([]string, 0, len(chain)+1)
	out = append(out, chain...)
	return append(out, label)
}

// runString analyses a string the command will execute. A string that cannot
// be followed (depth cap) makes the command Dynamic.
func (b *builder) runString(idx int, code string, c ctx, label string) {
	if !b.analyzeString(code, c, label) {
		b.markDynamic(idx, noteRunStringDepth)
	}
}
