package shell

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// fieldAcc collects the fields of one word while its segments are read.
type fieldAcc struct {
	b       *builder
	out     []field
	cur     strings.Builder
	started bool
	glob    bool
}

// flush ends the field that is being built, if any.
func (f *fieldAcc) flush() {
	if f.started {
		f.b.spend(f.cur.Len())
		f.out = append(f.out, field{text: f.cur.String(), glob: f.glob})
	}
	f.cur.Reset()
	f.started, f.glob = false, false
}

// literal appends a segment that never splits.
func (f *fieldAcc) literal(sg seg) {
	f.cur.WriteString(sg.s)
	f.started = true
	f.glob = f.glob || sg.glob
}

// split appends the result of an unquoted expansion, which bash splits on
// whitespace. It reports false when the text held no words, so the caller
// knows no new field was started.
func (f *fieldAcc) split(s string) bool {
	words := splitIFS(s)
	if len(words) == 0 {
		if s != "" {
			f.flush()
		}
		return false
	}
	if startsWithSpace(s) {
		f.flush()
	}
	for i, word := range words {
		f.cur.WriteString(word)
		f.started = true
		f.glob = f.glob || hasGlobMeta(word)
		if i < len(words)-1 {
			f.flush()
		}
	}
	if endsWithSpace(s) {
		f.flush()
	}
	return true
}

// fieldsOf resolves one brace-free word. orig is the word as written, used
// for the text of dynamic fields.
func (b *builder) fieldsOf(w, orig *syntax.Word, sc *scope) []field {
	var segs []seg
	if !b.segments(&segs, w.Parts, sc, false) {
		return b.dynField(orig)
	}
	acc := fieldAcc{b: b}
	for _, sg := range segs {
		switch {
		case !sg.split:
			acc.literal(sg)
		case b.ifsTouched:
			return b.dynField(orig)
		case acc.split(sg.s) && len(acc.out) > b.lim.MaxFields:
			b.note(noteTooManyFields)
			return []field{{text: b.wordSrc(orig), dyn: true}}
		}
	}
	acc.flush()
	return acc.out
}

// splitIFS splits on the default IFS, space, tab and newline. Other Unicode
// spaces stay inside a field, exactly as in bash.
func splitIFS(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' })
}

func startsWithSpace(s string) bool { return s != "" && strings.ContainsRune(" \t\n", rune(s[0])) }

func endsWithSpace(s string) bool {
	return s != "" && strings.ContainsRune(" \t\n", rune(s[len(s)-1]))
}
