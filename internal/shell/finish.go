package shell

import "strings"

// finish derives the summary flags once the commands are known.
func (b *builder) finish() {
	an := b.a
	for i := range an.Commands {
		c := &an.Commands[i]
		if hasOddName(c) {
			// echo\ test, a command word with an invisible character, or
			// zsh's =cmd: bash and a human reader disagree about the name.
			c.Dynamic = true
			b.note(noteCommandWordOddity)
		}
		if c.Name == "" {
			c.Dynamic = true
		}
		an.Dynamic = an.Dynamic || c.Dynamic || anyDynamicRedirect(c.Redirects)
	}
	if an.Unparseable || an.Obscured {
		an.Dynamic = true
	}
	b.finishCaptures()
	an.Notes = b.notes.list
}

// hasOddName reports whether the command word hides something from a reader.
func hasOddName(c *Command) bool {
	return c.Name != "" && (strings.ContainsAny(c.Name, " \t\n") || hasObscuring(c.Path) || strings.HasPrefix(c.Path, "="))
}

// anyDynamicRedirect reports whether any redirect target is unknown, duplications
// included. Command.Dynamic leaves duplications out, the summary does not.
func anyDynamicRedirect(rs []Redirect) bool {
	for _, r := range rs {
		if r.Dynamic {
			return true
		}
	}
	return false
}
