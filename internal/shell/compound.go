package shell

import "mvdan.cc/sh/v3/syntax"

// compound analyses the statements that are made of other statements. It
// reports false for a construct this analysis does not know, which the caller
// turns into an Unparseable result.
func (b *builder) compound(s *syntax.Stmt, c ctx) bool {
	return b.structural(s, c) || b.clause(s.Cmd, c) || b.scanned(s.Cmd, c)
}

// structural handles pipelines and lists, groups, functions and the time and
// coproc prefixes.
func (b *builder) structural(s *syntax.Stmt, c ctx) bool {
	switch cmd := s.Cmd.(type) {
	case *syntax.BinaryCmd:
		b.binary(s, cmd, c)
	case *syntax.Subshell:
		inner := c
		inner.sc = newScope(c.sc, false)
		b.stmts(cmd.Stmts, inner)
	case *syntax.Block:
		b.stmts(cmd.Stmts, c)
	case *syntax.FuncDecl:
		b.funcDecl(cmd, c)
	case *syntax.TimeClause:
		b.timeClause(cmd, c)
	case *syntax.CoprocClause:
		b.coproc(cmd, c)
	default:
		return false
	}
	return true
}

// clause handles if, loops and case.
func (b *builder) clause(cmd syntax.Command, c ctx) bool {
	switch cmd := cmd.(type) {
	case *syntax.IfClause:
		b.ifClause(cmd, c)
	case *syntax.WhileClause:
		cc := cond(c)
		b.stmts(cmd.Cond, cc)
		b.stmts(cmd.Do, cc)
	case *syntax.ForClause:
		b.forClause(cmd, c)
	case *syntax.CaseClause:
		b.caseClause(cmd, c)
	default:
		return false
	}
	return true
}

// scanned handles the constructs that hold no statements of their own but may
// contain substitutions.
func (b *builder) scanned(cmd syntax.Command, c ctx) bool {
	switch cmd := cmd.(type) {
	case *syntax.TestClause:
		b.scan(cmd, c)
		b.testSubscripts(cmd, c)
	case *syntax.ArithmCmd, *syntax.LetClause, *syntax.TestDecl:
		b.scan(cmd, c)
	default:
		return false
	}
	return true
}
