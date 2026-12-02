package shell

import (
	"iter"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/syntax"
)

// field is one word after expansion. When dyn is set, text is the word as it
// was written, because its value is not known.
type field struct {
	text string
	dyn  bool
	glob bool
}

// expandWord resolves one command-line word into fields, handling brace
// expansion, quoting, parameter expansion and field splitting. Command and
// process substitutions inside the word are analysed as commands.
func (b *builder) expandWord(w *syntax.Word, c ctx) []field {
	b.scan(w, c)
	var out []field
	n := 0
	for v, err := range braceVariants(w) {
		n++
		if err != nil || n > b.lim.MaxBraceWords {
			b.note(noteBraceExpansion)
			return []field{{text: b.wordSrc(w), dyn: true}}
		}
		out = append(out, b.fieldsOf(v, w, c.sc)...)
		if len(out) > b.lim.MaxWordFields {
			b.note(noteTooManyFields)
			return []field{{text: b.wordSrc(w), dyn: true}}
		}
	}
	return out
}

// braceVariants yields the words that brace expansion makes of w, or w itself
// when it has no braces.
func braceVariants(w *syntax.Word) iter.Seq2[*syntax.Word, error] {
	if syntax.SplitBraces(w) {
		return expand.BracesSeq(nil, w)
	}
	return func(yield func(*syntax.Word, error) bool) { yield(w, nil) }
}

// dynField is the single dynamic field of a word that cannot be resolved. It
// is the word as written, charged against the work budget.
func (b *builder) dynField(orig *syntax.Word) []field {
	src := b.wordSrc(orig)
	b.spend(len(src))
	return []field{{text: src, dyn: true}}
}
