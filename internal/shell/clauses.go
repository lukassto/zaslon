package shell

import "mvdan.cc/sh/v3/syntax"

func cond(c ctx) ctx {
	c.cond++
	return c
}

func (b *builder) ifClause(cl *syntax.IfClause, c ctx) {
	cc := cond(c)
	for ; cl != nil; cl = cl.Else {
		b.stmts(cl.Cond, cc)
		b.stmts(cl.Then, cc)
	}
}

func (b *builder) forClause(cl *syntax.ForClause, c ctx) {
	switch loop := cl.Loop.(type) {
	case *syntax.WordIter:
		for _, w := range loop.Items {
			b.scan(w, c)
		}
		if loop.Name != nil {
			c.sc.set(loop.Name.Value, value{}, false)
		}
		for _, n := range loop.Names {
			c.sc.set(n.Value, value{}, false)
		}
	case *syntax.CStyleLoop:
		b.scan(loop, c)
	}
	b.stmts(cl.Do, cond(c))
}

func (b *builder) caseClause(cl *syntax.CaseClause, c ctx) {
	b.scan(cl.Word, c)
	cc := cond(c)
	for _, item := range cl.Items {
		for _, p := range item.Patterns {
			b.scan(p, c)
		}
		b.stmts(item.Stmts, cc)
	}
}

// funcDecl walks a function body. The body runs when the function is called,
// with whatever the variables hold by then, so it sees an opaque scope.
func (b *builder) funcDecl(fn *syntax.FuncDecl, c ctx) {
	inner := cond(c)
	inner.sc = newScope(c.sc, true)
	if fn.Body != nil {
		b.stmt(fn.Body, inner)
	}
	for _, w := range fn.Args {
		b.scan(w, c)
	}
}

func (b *builder) timeClause(cl *syntax.TimeClause, c ctx) {
	inner := c
	inner.chain = appendChain(c.chain, "time")
	if cl.Stmt != nil {
		b.stmt(cl.Stmt, inner)
	}
}

func (b *builder) coproc(cl *syntax.CoprocClause, c ctx) {
	if cl.Name != nil {
		b.scan(cl.Name, c)
	}
	if cl.Stmt != nil {
		b.stmt(cl.Stmt, c)
	}
}
