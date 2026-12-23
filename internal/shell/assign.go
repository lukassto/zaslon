package shell

import "mvdan.cc/sh/v3/syntax"

// assign resolves one assignment and returns "NAME=value" (the value as
// written when it is unknown) and whether it was dynamic.
func (b *builder) assign(a *syntax.Assign, c ctx, apply bool) (string, bool) {
	first := len(b.a.Commands)
	b.scan(a, c)
	if a.Name == nil {
		return b.wordSrc(a), true
	}
	name := a.Name.Value
	if apply {
		b.noteCapture(a, name, first)
	}
	if name == "IFS" {
		b.ifsTouched = true
		b.note(noteIFSAssigned)
	}
	if a.Naked {
		return name, false
	}
	text, ok := b.assignValue(a, name, c)
	if !ok {
		if apply {
			c.sc.set(name, value{}, false)
		}
		return b.unresolvedAssign(a, name), true
	}
	if apply {
		c.sc.set(name, value{s: text, kind: kindKnown}, c.cond > 0 || b.namerefSeen)
	}
	return name + "=" + text, false
}

// unresolvedAssign is the text of an assignment whose value is unknown: the
// assignment as written.
func (b *builder) unresolvedAssign(a *syntax.Assign, name string) string {
	if a.Value != nil {
		return name + "=" + b.wordSrc(a.Value)
	}
	return b.wordSrc(a)
}

// assignValue resolves the value of an assignment. It reports false when the
// value is unknown: an array, a value that depends on something unknown, or
// += onto an unknown value.
func (b *builder) assignValue(a *syntax.Assign, name string, c ctx) (string, bool) {
	if a.Array != nil || a.Index != nil {
		return "", false
	}
	s, ok := b.joinWord(a.Value, c.sc)
	if !ok {
		// A value that starts with $HOME is the path below the home directory.
		w, home := b.homePrefixed(a.Value, c.sc)
		if !home {
			return "", false
		}
		if s, ok = b.joinWord(w, c.sc); !ok {
			return "", false
		}
	}
	if !a.Append {
		return s, true
	}
	switch old := c.sc.lookup(name); old.kind {
	case kindUnknown, kindGlob:
		return "", false
	case kindKnown:
		return old.s + s, true
	case kindUnset:
		return s, true
	}
	return s, true
}
