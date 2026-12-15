package shell

import (
	"mvdan.cc/sh/v3/syntax"
)

// seg is a piece of a word with the quoting that matters for field splitting
// and globbing.
type seg struct {
	s string
	// split marks the result of an unquoted expansion: bash splits it into
	// fields on whitespace. Quoted text and literals never split.
	split bool
	// glob marks an unquoted glob character.
	glob bool
}

// segments appends the pieces of a word. It reports false when the word
// depends on something unknown. quoted is true inside double quotes.
func (b *builder) segments(dst *[]seg, parts []syntax.WordPart, sc *scope, quoted bool) bool {
	for _, p := range parts {
		if !b.segment(dst, p, sc, quoted) {
			return false
		}
		if len(*dst) > b.lim.MaxWordParts {
			b.note(noteTooManyParts)
			return false
		}
	}
	return true
}

// segment appends the piece for one part of a word.
func (b *builder) segment(dst *[]seg, p syntax.WordPart, sc *scope, quoted bool) bool {
	switch p := p.(type) {
	case *syntax.Lit:
		*dst = append(*dst, literalSeg(p.Value, quoted))
	case *syntax.SglQuoted:
		*dst = append(*dst, seg{s: singleQuoted(p)})
	case *syntax.DblQuoted:
		return b.doubleQuoted(dst, p, sc)
	case *syntax.ParamExp:
		s, ok := b.param(p, sc)
		if !ok {
			return false
		}
		*dst = append(*dst, seg{s: s, split: !quoted, glob: globParam(p, sc)})
	case *syntax.ExtGlob:
		*dst = append(*dst, seg{s: p.Op.String() + p.Pattern.Value + ")", glob: true})
	default:
		// Command and process substitution, arithmetic, leftover braces.
		return false
	}
	return true
}

func literalSeg(value string, quoted bool) seg {
	if quoted {
		return seg{s: unescapeDouble(value)}
	}
	s, glob := unescapeBare(value)
	return seg{s: s, glob: glob}
}

// singleQuoted returns the text of '...' or $'...'.
func singleQuoted(q *syntax.SglQuoted) string {
	if q.Dollar {
		return decodeANSIC(q.Value)
	}
	return q.Value
}

func (b *builder) doubleQuoted(dst *[]seg, q *syntax.DblQuoted, sc *scope) bool {
	if len(q.Parts) == 0 {
		*dst = append(*dst, seg{})
		return true
	}
	return b.segments(dst, q.Parts, sc, true)
}
