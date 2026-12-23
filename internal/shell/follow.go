package shell

import "strings"

// followCall is what a follower is told about the command that finally runs.
type followCall struct {
	// idx is the index of the command in Analysis.Commands.
	idx int
	// name is the command name, args its resolved arguments.
	name string
	args []field
	// c is the context of the command, with the wrapper chain that led to it.
	c  ctx
	in cmdInput
	// assigns are the NAME=value words in front of the command, from the line
	// and from wrappers such as env.
	assigns []string
}

// followHandler follows what one kind of command executes.
type followHandler func(b *builder, fc *followCall)

// newHandlers maps each kind of follower to its code. The data files decide
// which command names have which kind.
func newHandlers() map[followKind]followHandler {
	return map[followKind]followHandler{
		followShell:  (*builder).followShell,
		followEval:   (*builder).followEval,
		followSource: (*builder).followSource,
		followTrap:   (*builder).followTrap,
		followSSH:    (*builder).followSSH,
		followDocker: (*builder).followDocker,
		followKube:   (*builder).followKube,
		followFind:   (*builder).followFind,
		followWatch:  (*builder).followWatch,
		followSu:     (*builder).followSu,
		followUnset:  (*builder).followUnset,
		followPrintf: (*builder).followPrintf,
		followRead:   (*builder).followRead,
	}
}

// follow dispatches on the command that finally runs.
func (b *builder) follow(fc *followCall) {
	if b.funcs[fc.name] {
		// The body of a function runs in this shell and may assign anything.
		fc.c.sc.forget()
	}
	if kind, ok := b.cfg.cmds.followers[fc.name]; ok {
		b.handlers[kind](b, fc)
	}
	if len(b.cfg.cmds.optionExec[fc.name]) > 0 {
		b.followOptions(fc)
	}
	if b.cfg.cmds.subscript[fc.name] {
		b.checkSubscripts(fc.idx, fc.args)
	}
	if sh, name := b.cfg.win.lookup(fc.name); sh != winNone {
		b.followWindows(fc, sh, name)
	}
	if lang := b.cfg.interps.lookup(fc.name); lang != "" {
		b.followInterpreter(fc.idx, lang, fc.args, fc.in)
	}
}

func (b *builder) checkSubscripts(idx int, args []field) {
	for _, a := range args {
		if hidesSubstitution(a.text) {
			b.markDynamic(idx, noteSubscriptBuiltin)
			return
		}
	}
}

// followUnset keeps the scope honest for unset.
func (b *builder) followUnset(fc *followCall) {
	for _, a := range fc.args {
		if !strings.HasPrefix(a.text, "-") && validName(a.text) {
			fc.c.sc.set(a.text, value{kind: kindUnset}, fc.c.cond > 0)
		}
	}
}

// followPrintf keeps the scope honest for printf -v.
func (b *builder) followPrintf(fc *followCall) {
	if len(fc.args) == 0 {
		return
	}
	first := fc.args[0].text
	switch {
	case first == "-v" && len(fc.args) > 1:
		fc.c.sc.set(strings.SplitN(fc.args[1].text, "[", 2)[0], value{}, false)
	case strings.HasPrefix(first, "-v") && len(first) > 2:
		// printf -vNAME writes the same variable as printf -v NAME.
		fc.c.sc.set(strings.SplitN(first[2:], "[", 2)[0], value{}, false)
	}
}

// followRead keeps the scope honest for the builtins that read into variables.
func (b *builder) followRead(fc *followCall) {
	named := false
	for _, a := range fc.args {
		if validName(a.text) {
			fc.c.sc.set(a.text, value{}, false)
			named = true
		}
	}
	if !named {
		fc.c.sc.set("REPLY", value{}, false)
	}
}
