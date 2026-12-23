package shell

import "mvdan.cc/sh/v3/syntax"

// binary handles pipelines, && and ||. The right side of && and || only
// runs on some paths, which matters for assignments.
func (b *builder) binary(s *syntax.Stmt, cmd *syntax.BinaryCmd, c ctx) {
	if cmd.Op == syntax.AndStmt {
		b.andChain(cmd, c)
		return
	}
	if !isPipe(cmd) {
		b.stmt(cmd.X, c)
		b.stmt(cmd.Y, cond(c))
		return
	}
	var elems []*syntax.Stmt
	b.flattenPipe(s, &elems)
	pipe := len(b.a.Pipelines)
	b.a.Pipelines = append(b.a.Pipelines, nil)
	for i, e := range elems {
		ec := c
		ec.pipe, ec.pos = pipe, i
		// Every element of a pipeline runs in its own subshell.
		ec.sc = newScope(c.sc, false)
		b.stmt(e, ec)
	}
}

func isPipe(cmd *syntax.BinaryCmd) bool {
	return cmd.Op == syntax.Pipe || cmd.Op == syntax.PipeAll
}

// flattenPipe lists the elements of a chain of pipes in order.
func (b *builder) flattenPipe(s *syntax.Stmt, out *[]*syntax.Stmt) {
	b.enter()
	defer b.leave()
	if bc, ok := s.Cmd.(*syntax.BinaryCmd); ok && isPipe(bc) && len(s.Redirs) == 0 {
		b.flattenPipe(bc.X, out)
		b.flattenPipe(bc.Y, out)
		return
	}
	*out = append(*out, s)
}
