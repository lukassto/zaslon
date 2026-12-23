package shell

import "mvdan.cc/sh/v3/syntax"

// assignment is the result of one NAME=value word.
type assignment struct {
	name string
	// text is "NAME=value", the value as written where it is unknown, with the
	// parts that are known filled in.
	text string
	// dyn is true when the value is not known.
	dyn bool
	// unknown is true when the value holds an expansion that stays unknown,
	// other than the old value of the variable itself and the variables of
	// assign.known_vars in data/commands.yml.
	unknown bool
}

// assign resolves one assignment.
func (b *builder) assign(a *syntax.Assign, c ctx, apply bool) assignment {
	first := len(b.a.Commands)
	b.scan(a, c)
	if a.Name == nil {
		return assignment{text: b.wordSrc(a), dyn: true, unknown: true}
	}
	name := a.Name.Value
	r := assignment{name: name}
	if apply {
		b.noteCapture(a, name, first)
	}
	if name == "IFS" {
		b.ifsTouched = true
		b.note(noteIFSAssigned)
	}
	if a.Naked {
		r.text = name
		return r
	}
	text, ok := b.assignValue(a, name, c)
	if !ok {
		if apply {
			c.sc.set(name, value{}, false)
		}
		r.text, r.unknown = b.unresolvedAssign(a, name, c.sc)
		r.dyn = true
		return r
	}
	if apply {
		c.sc.set(name, value{s: text, kind: kindKnown}, c.cond > 0 || b.namerefSeen)
	}
	r.text = name + "=" + text
	return r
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
