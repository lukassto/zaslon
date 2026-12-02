package shell

import (
	"strconv"

	"mvdan.cc/sh/v3/syntax"
)

// paramSlice handles ${x:off:len} with literal integers.
func (b *builder) paramSlice(sl *syntax.Slice, v value) (string, bool) {
	if v.kind == kindUnknown {
		return "", false
	}
	runes := []rune(v.s)
	off, ok := 0, true
	if sl.Offset != nil {
		off, ok = constInt(sl.Offset)
	}
	if !ok {
		return "", false
	}
	if off < 0 {
		off += len(runes)
	}
	if off < 0 || off > len(runes) {
		return "", false
	}
	end, ok := sliceEnd(sl, off, len(runes))
	if !ok {
		return "", false
	}
	return string(runes[off:end]), true
}

// sliceEnd returns the end index of the slice that starts at off in a string
// of n runes.
func sliceEnd(sl *syntax.Slice, off, n int) (int, bool) {
	if sl.Length == nil {
		return n, true
	}
	l, ok := constInt(sl.Length)
	if !ok {
		return 0, false
	}
	end := n + l
	if l >= 0 {
		end = min(off+l, n)
	}
	return end, end >= off
}

// constInt evaluates a literal integer arithmetic expression, with an
// optional sign. Anything else is not constant for our purposes.
func constInt(e syntax.ArithmExpr) (int, bool) {
	switch e := e.(type) {
	case *syntax.Word:
		n, err := strconv.Atoi(e.Lit())
		return n, err == nil
	case *syntax.UnaryArithm:
		return signedInt(e)
	case *syntax.ParenArithm:
		return constInt(e.X)
	}
	return 0, false
}

// signedInt evaluates +n and -n.
func signedInt(e *syntax.UnaryArithm) (int, bool) {
	if e.Op != syntax.Minus && e.Op != syntax.Plus {
		return 0, false
	}
	n, ok := constInt(e.X)
	if e.Op == syntax.Minus {
		n = -n
	}
	return n, ok
}
