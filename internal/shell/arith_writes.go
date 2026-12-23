package shell

import "mvdan.cc/sh/v3/syntax"

// arithWrites keeps the scope honest for assignments inside arithmetic:
// (( n = 3 )), let n+=1, $(( n++ )) and the like write a variable that the
// scope may hold as a literal. The variable is unknown from then on. A target
// that is not a plain name (an indirect or computed one) may be any variable,
// so everything is forgotten.
func (b *builder) arithWrites(node syntax.Node, c ctx) {
	var target syntax.ArithmExpr
	switch n := node.(type) {
	case *syntax.BinaryArithm:
		if !assignsArith(n.Op) {
			return
		}
		target = n.X
	case *syntax.UnaryArithm:
		if n.Op != syntax.Inc && n.Op != syntax.Dec {
			return
		}
		target = n.X
	default:
		return
	}
	if name, ok := arithTarget(target); ok {
		c.sc.set(name, value{}, false)
		return
	}
	c.sc.forget()
}

// assignsArith reports the assignment operators of arithmetic.
func assignsArith(op syntax.BinAritOperator) bool {
	switch op { //nolint:exhaustive // every other operator only reads its operands
	case syntax.Assgn, syntax.AddAssgn, syntax.SubAssgn, syntax.MulAssgn, syntax.QuoAssgn,
		syntax.RemAssgn, syntax.AndAssgn, syntax.OrAssgn, syntax.XorAssgn, syntax.ShlAssgn,
		syntax.ShrAssgn, syntax.AndBoolAssgn, syntax.OrBoolAssgn, syntax.XorBoolAssgn, syntax.PowAssgn:
		return true
	}
	return false
}

// arithTarget returns the variable an arithmetic assignment writes, without a
// subscript, when the target is written as a plain name.
func arithTarget(x syntax.ArithmExpr) (string, bool) {
	w, ok := x.(*syntax.Word)
	if !ok || len(w.Parts) != 1 {
		return "", false
	}
	lit, ok := w.Parts[0].(*syntax.Lit)
	if !ok {
		return "", false
	}
	name := lit.Value
	for i := 0; i < len(name); i++ {
		if name[i] == '[' {
			name = name[:i]
			break
		}
	}
	return name, validName(name)
}
