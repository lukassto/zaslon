package shell

import (
	"strconv"
	"unicode/utf8"

	"mvdan.cc/sh/v3/syntax"
)

// param resolves a parameter expansion against the scope. It handles plain
// names, defaults and alternatives, length, substring and literal
// replacement. Everything else, and everything that touches an unknown
// variable, is dynamic.
func (b *builder) param(p *syntax.ParamExp, sc *scope) (string, bool) {
	if !plainParam(p) {
		return "", false
	}
	name := p.Param.Value
	if !validName(name) {
		return "", false
	}
	if name == "IFS" {
		b.note(noteIFSUsed)
		return "", false
	}
	v := sc.lookup(name)
	switch {
	case p.Length:
		return paramLength(v)
	case p.Slice != nil:
		return b.paramSlice(p.Slice, v)
	case p.Repl != nil:
		return b.paramReplace(p.Repl, v, sc)
	case p.Exp != nil:
		return b.paramOperator(p.Exp, v, sc)
	}
	return v.s, v.kind != kindUnknown
}

// plainParam reports whether the expansion uses only the forms that param
// can resolve.
func plainParam(p *syntax.ParamExp) bool {
	return p.Param != nil && !hasParamFlags(p) && !hasParamIndexing(p) &&
		p.Split == syntax.OptUnset && p.GlobSubst == syntax.OptUnset && p.RcExpand == syntax.OptUnset
}

// hasParamFlags reports zsh-style flags and the indirect and test forms.
func hasParamFlags(p *syntax.ParamExp) bool {
	return p.Flags != nil || p.NestedParam != nil || p.Excl || p.Width || p.IsSet
}

// hasParamIndexing reports array subscripts, modifiers and name listing.
func hasParamIndexing(p *syntax.ParamExp) bool {
	return p.Index != nil || len(p.Subscripts) > 0 || len(p.Modifiers) > 0 || p.Names != 0
}

// paramLength handles ${#x}.
func paramLength(v value) (string, bool) {
	if v.kind == kindUnknown {
		return "", false
	}
	return strconv.Itoa(utf8.RuneCountInString(v.s)), true
}

// validName reports whether s is a plain shell variable name. Special
// parameters ($1, $@, $?) are not, and are always dynamic here.
func validName(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '_', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case c >= '0' && c <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}
