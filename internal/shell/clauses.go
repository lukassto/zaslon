package shell

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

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

// forClause walks a for loop. When every word of the list is a literal or a
// rooted glob, the body is analysed once per word with the loop variable bound
// to it, which is what bash runs, so a command or path built from the variable
// is judged by its real value like one built from an assignment. A glob word
// that starts at / or ~ binds the variable to the pattern (kindGlob): `cat "$f"`
// in a loop over `~/.ssh/id_*` reads what `cat ~/.ssh/id_*` reads. A relative
// glob names files of the working directory, the everyday loop over sources or
// reports, and binds the variable as unknown like before. So does a list that
// holds an unknown variable or a substitution, or one that is too long; the
// body is then analysed once.
func (b *builder) forClause(cl *syntax.ForClause, c ctx) {
	switch loop := cl.Loop.(type) {
	case *syntax.WordIter:
		b.wordLoop(cl, loop, c)
		return
	case *syntax.CStyleLoop:
		b.scan(loop, c)
	}
	b.stmts(cl.Do, cond(c))
}

// wordLoop walks `for name in words`. The words are expanded once, so their
// substitutions are analysed once.
func (b *builder) wordLoop(cl *syntax.ForClause, loop *syntax.WordIter, c ctx) {
	words, known := b.loopWords(loop, c)
	if loop.Name != nil && known && b.reserveLoop(len(words)) {
		for _, w := range words {
			k := kindKnown
			if w.glob {
				k = kindGlob
			}
			c.sc.set(loop.Name.Value, value{s: w.text, kind: k}, false)
			b.forgetSubstitutions(cl.Do)
			b.stmts(cl.Do, cond(c))
		}
		c.sc.set(loop.Name.Value, value{}, false)
		return
	}
	if loop.Name != nil {
		c.sc.set(loop.Name.Value, value{}, false)
	}
	for _, n := range loop.Names {
		c.sc.set(n.Value, value{}, false)
	}
	b.stmts(cl.Do, cond(c))
}

// loopWords expands the word list. known is false when any field is unknown
// or a relative glob, or when the list is empty (`for x; do` loops over the
// arguments).
func (b *builder) loopWords(loop *syntax.WordIter, c ctx) (words []field, known bool) {
	known = len(loop.Items) > 0
	for _, w := range loop.Items {
		for _, f := range b.expandWord(w, c) {
			known = known && !f.dyn && (!f.glob || rootedGlob(f.text))
			words = append(words, f)
		}
	}
	return words, known && len(words) > 0
}

// rootedGlob reports a glob that names an absolute place: it starts at the
// root or at a home directory.
func rootedGlob(s string) bool {
	return strings.HasPrefix(s, "/") || strings.HasPrefix(s, "~")
}

// reserveLoop charges the iterations of one loop against the budget of the
// whole analysis and reports whether the loop may be unrolled. A loop over
// the limit keeps its variable unknown, which is the strict reading.
func (b *builder) reserveLoop(n int) bool {
	if n > b.lim.MaxLoopWords || b.unrolled+n > b.lim.MaxLoopIterations {
		return false
	}
	b.unrolled += n
	return true
}

// forgetSubstitutions lets the substitutions of a loop body be analysed again
// for the next word, because the same node runs with another value.
func (b *builder) forgetSubstitutions(body []*syntax.Stmt) {
	for _, st := range body {
		syntax.Walk(st, func(node syntax.Node) bool {
			if _, _, ok := substitution(node); ok {
				delete(b.visited, node)
			}
			return true
		})
	}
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
	if fn.Name != nil {
		b.funcs[fn.Name.Value] = true
	}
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
		// The coprocess name becomes an array holding its descriptors.
		if name := cl.Name.Lit(); validName(name) {
			c.sc.set(name, value{}, false)
		} else {
			c.sc.forget()
		}
	} else {
		c.sc.set("COPROC", value{}, false)
	}
	if cl.Stmt != nil {
		b.stmt(cl.Stmt, c)
	}
}
