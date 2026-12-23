package shell

import "mvdan.cc/sh/v3/syntax"

// andChain walks a chain a && b && c. Every command after the first runs only
// when all before it succeeded, so an assignment in the chain is certain for
// the commands after it: `cd x && S=/a && $S/run` runs the command $S/run
// names. After the chain the same assignment is only conditional, because the
// chain may have stopped before it, so every variable the chain wrote is
// unknown from then on (and everything is, after an eval or source).
func (b *builder) andChain(cmd *syntax.BinaryCmd, c ctx) {
	var items []*syntax.Stmt
	b.flattenAnd(cmd.X, &items)
	b.flattenAnd(cmd.Y, &items)
	b.stmt(items[0], c)
	chain := c
	chain.sc = newScope(c.sc, false)
	for _, it := range items[1:] {
		b.stmt(it, chain)
	}
	if chain.sc.opaque {
		c.sc.forget()
		return
	}
	for name := range chain.sc.vars {
		c.sc.set(name, value{}, false)
	}
}

// flattenAnd lists the commands of a chain of && in order. A group, a
// pipeline or a command with its own redirects ends the chain.
func (b *builder) flattenAnd(s *syntax.Stmt, out *[]*syntax.Stmt) {
	b.enter()
	defer b.leave()
	if bc, ok := s.Cmd.(*syntax.BinaryCmd); ok && bc.Op == syntax.AndStmt && len(s.Redirs) == 0 && !s.Background && !s.Negated {
		b.flattenAnd(bc.X, out)
		b.flattenAnd(bc.Y, out)
		return
	}
	*out = append(*out, s)
}
