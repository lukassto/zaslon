package shell

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// paramOperator handles the default and alternative operators. They are the
// ones that obfuscation uses to hide a literal behind an unset variable.
func (b *builder) paramOperator(name string, e *syntax.Expansion, v value, sc *scope) (string, bool) {
	if v.kind == kindUnknown {
		return "", false
	}
	set := v.kind == kindKnown
	nonEmpty := set && v.s != ""
	operand := func() (string, bool) { return b.joinWord(e.Word, sc) }
	op := e.Op
	if op == syntax.DefaultUnsetOrNull {
		return keepOr(v.s, nonEmpty, operand)
	}
	if op == syntax.DefaultUnset {
		return keepOr(v.s, set, operand)
	}
	if op == syntax.AlternateUnsetOrNull {
		return operandIf(nonEmpty, operand)
	}
	if op == syntax.AlternateUnset {
		return operandIf(set, operand)
	}
	if op == syntax.AssignUnsetOrNull || op == syntax.AssignUnset {
		return assignOperator(name, op, v, sc)
	}
	return "", false
}

// assignOperator handles ${x:=word} and ${x=word}. When the variable is empty
// or unset they assign the operand to it, so it is no longer what the scope
// remembers, and the expansion is not known. Only the case that does not
// assign is static.
func assignOperator(name string, op syntax.ParExpOperator, v value, sc *scope) (string, bool) {
	keep := v.kind == kindKnown && (v.s != "" || op == syntax.AssignUnset)
	if !keep {
		sc.set(name, value{}, false)
	}
	return v.s, keep
}

// keepOr is ${x:-word}: the value when keep holds, otherwise the operand.
func keepOr(val string, keep bool, operand func() (string, bool)) (string, bool) {
	if keep {
		return val, true
	}
	return operand()
}

// operandIf is ${x:+word}: the operand when use holds, otherwise nothing.
func operandIf(use bool, operand func() (string, bool)) (string, bool) {
	if use {
		return operand()
	}
	return "", true
}

// paramReplace handles ${x/pat/rep} and ${x//pat/rep} for patterns without
// glob characters or anchors.
func (b *builder) paramReplace(r *syntax.Replace, v value, sc *scope) (string, bool) {
	if v.kind == kindUnknown || r.Orig == nil {
		return "", false
	}
	orig, ok := b.joinWord(r.Orig, sc)
	if !ok || !literalPattern(orig) {
		return "", false
	}
	with, ok := b.joinWord(r.With, sc)
	if !ok {
		return "", false
	}
	if r.All {
		return strings.ReplaceAll(v.s, orig, with), true
	}
	return strings.Replace(v.s, orig, with, 1), true
}

// literalPattern reports whether a replacement pattern matches itself only:
// not empty, no glob characters and no anchor.
func literalPattern(p string) bool {
	return p != "" && !strings.ContainsAny(p, `*?[\`) && p[0] != '#' && p[0] != '%'
}
