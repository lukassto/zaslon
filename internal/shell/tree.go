package shell

import "mvdan.cc/sh/v3/syntax"

func (b *builder) stmts(list []*syntax.Stmt, c ctx) {
	for _, s := range list {
		b.stmt(s, c)
	}
}

// enter guards the recursion over the syntax tree.
func (b *builder) enter() {
	b.depth++
	if b.depth > b.lim.MaxTreeDepth {
		b.abort(noteTreeDepth)
	}
}

func (b *builder) leave() { b.depth-- }

// stmt analyses one statement. Commands of compound statements are emitted
// in source order.
func (b *builder) stmt(s *syntax.Stmt, c ctx) {
	b.enter()
	defer b.leave()
	start := len(b.a.Commands)
	if s.Background {
		// A command in the background runs in a subshell: its assignments
		// never reach the rest of the line.
		c.sc = newScope(c.sc, false)
	}
	if b.leaf(s, c) {
		return
	}
	if !b.compound(s, c) {
		b.note(noteUnsupported)
		b.a.Unparseable = true
		return
	}
	b.copyRedirects(s, c, start)
}

// leaf handles the statements that are a single command and take their own
// redirections: the null command, a simple command and a declaration.
func (b *builder) leaf(s *syntax.Stmt, c ctx) bool {
	switch cmd := s.Cmd.(type) {
	case nil:
		b.nullCommand(b.redirects(s.Redirs, c), assigned{}, c, b.stmtSrc(s))
	case *syntax.CallExpr:
		b.call(cmd, s, c)
	case *syntax.DeclClause:
		b.decl(cmd, s, c)
	default:
		return false
	}
	return true
}

func (b *builder) stmtSrc(s *syntax.Stmt) string {
	return b.raw(b.wordSrc(s))
}

// copyRedirects applies the redirections of a compound command to everything
// inside it. Copying them onto each inner command keeps a write to a protected
// file visible on the commands the caller inspects. start is the index of the
// first command the statement produced.
func (b *builder) copyRedirects(s *syntax.Stmt, c ctx, start int) {
	if len(s.Redirs) == 0 {
		return
	}
	rs := b.redirects(s.Redirs, c)
	for i := start; i < len(b.a.Commands); i++ {
		cmd := &b.a.Commands[i]
		cmd.Redirects = append(cmd.Redirects, rs...)
		cmd.Dynamic = cmd.Dynamic || unknownTarget(rs)
	}
	if len(b.a.Commands) == start {
		b.nullCommand(rs, assigned{}, c, b.stmtSrc(s))
	}
}
