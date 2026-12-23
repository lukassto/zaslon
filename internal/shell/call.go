package shell

import "mvdan.cc/sh/v3/syntax"

// cmdInput carries what belongs to a simple command besides its words.
type cmdInput struct {
	redirs  []Redirect
	assigns assigned
	raw     string
}

// call analyses a simple command: prefix assignments, words, redirections.
func (b *builder) call(cmd *syntax.CallExpr, s *syntax.Stmt, c ctx) {
	assigns := b.prefixAssigns(cmd.Assigns, c, len(cmd.Args) == 0)
	src := b.raw(b.wordSrc(cmd))
	fields := make([]field, 0, len(cmd.Args))
	for _, w := range cmd.Args {
		fields = append(fields, b.expandWord(w, c)...)
	}
	rs := b.redirects(s.Redirs, c)
	if len(fields) == 0 {
		// Only assignments, or words that expanded to nothing.
		b.nullCommand(rs, assigns, c, src)
		return
	}
	b.simpleCommand(fields, c, cmdInput{redirs: rs, assigns: assigns, raw: src})
}

// assigned holds the assignments of a command: their text, and the names of
// those whose value holds an expansion that stays unknown, see
// Command.UnknownAssigns.
type assigned struct {
	texts   []string
	unknown []string
}

// prefixAssigns resolves NAME=value words. With apply they change the scope
// (an assignment statement), otherwise they only decorate one command and do
// not leak.
func (b *builder) prefixAssigns(as []*syntax.Assign, c ctx, apply bool) assigned {
	var out assigned
	for _, a := range as {
		r := b.assign(a, c, apply)
		out.texts = append(out.texts, r.text)
		if r.unknown {
			out.unknown = append(out.unknown, r.name)
		}
	}
	return out
}
