package shell

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// decl analyses export, declare, local, readonly and typeset. They are
// recorded as commands so the caller can see what is exported or protected.
func (b *builder) decl(cl *syntax.DeclClause, s *syntax.Stmt, c ctx) {
	pre := b.prefixAssigns(cl.Assigns, c, false)
	cmd := Command{
		Name: cl.Variant.Value, Path: cl.Variant.Value, Assigns: pre.texts, UnknownAssigns: pre.unknown,
		Wrappers: chainCopy(c.chain), WrapperOpts: optsCopy(c.wopts), Raw: b.raw(b.wordSrc(cl)),
	}
	nameref := false
	for _, a := range cl.Args {
		if a.Name == nil {
			nameref = b.declWord(&cmd, a, c) || nameref
			continue
		}
		r := b.assign(a, c, true)
		cmd.addArg(r.text, r.dyn)
		if r.unknown {
			cmd.UnknownAssigns = append(cmd.UnknownAssigns, r.name)
		}
	}
	if nameref {
		b.namerefSeen = true
		c.sc.forget()
	}
	cmd.Redirects = b.redirects(s.Redirs, c)
	cmd.Dynamic = unknownTarget(cmd.Redirects)
	b.addCommand(cmd, c)
}

// declWord adds the words of an argument that is not an assignment (options
// and names). It reports whether one of them declares a nameref (-n).
func (b *builder) declWord(cmd *Command, a *syntax.Assign, c ctx) bool {
	nameref := false
	for _, f := range b.expandWord(a.Value, c) {
		nameref = nameref || (strings.HasPrefix(f.text, "-") && strings.Contains(f.text, "n"))
		cmd.addArg(f.text, f.dyn)
	}
	return nameref
}

// addArg appends an argument and records its index when it is dynamic.
func (c *Command) addArg(text string, dyn bool) {
	c.Args = append(c.Args, text)
	if dyn {
		c.DynamicArgs = append(c.DynamicArgs, len(c.Args)-1)
	}
}
