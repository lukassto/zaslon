package shell

import "mvdan.cc/sh/v3/syntax"

// scan analyses the command and process substitutions inside a node. Each
// substitution runs in its own subshell and gets its own pipelines.
func (b *builder) scan(n syntax.Node, c ctx) {
	if n == nil {
		return
	}
	syntax.Walk(n, func(node syntax.Node) bool {
		b.arithWrites(node, c)
		stmts, kind, ok := substitution(node)
		if !ok {
			return true
		}
		if b.visited[node] {
			return false
		}
		b.visited[node] = true
		inner := c
		inner.pipe, inner.sub, inner.sc = -1, kind, newScope(c.sc, false)
		b.stmts(stmts, inner)
		return false
	})
}

// substitution returns the statements and the Command.Sub kind of a command
// or process substitution, and false for any other node.
func substitution(node syntax.Node) ([]*syntax.Stmt, string, bool) {
	switch s := node.(type) {
	case *syntax.CmdSubst:
		return s.Stmts, "cmdsubst", true
	case *syntax.ProcSubst:
		return s.Stmts, "procsubst", true
	}
	return nil, "", false
}
