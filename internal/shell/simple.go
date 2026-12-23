package shell

import "strings"

// unwrapped is the state while wrappers are peeled off.
type unwrapped struct {
	words []field
	chain []string
	// wopts are the options of every wrapper peeled so far, and cur is the
	// name of the wrapper being read.
	wopts     []WrapperOption
	cur       string
	assigns   []string
	stdinArgs bool
	dynamic   bool
	// dirs and dirDynamic are the directories wrappers moved the command to.
	dirs       []string
	dirDynamic bool
}

// simpleCommand peels wrappers off the fields, records the command that
// finally runs and then follows what that command executes (shell strings,
// remote commands, find -exec, interpreter code).
func (b *builder) simpleCommand(fields []field, c ctx, in cmdInput) {
	st := b.peel(fields, c)
	if st.stdinArgs && c.pipe >= 0 && c.pos > 0 {
		// xargs appends what the element before it prints; a find there
		// prints the files its name tests select.
		st.words = append(st.words, b.found[[2]int{c.pipe, c.pos - 1}]...)
	}
	cmd := b.buildCommand(&st, in)
	idx := b.addCommand(cmd, c)
	if cmd.Name == "" {
		return
	}
	inner := c
	inner.chain = st.chain
	inner.wopts = st.wopts
	b.follow(&followCall{idx: idx, name: cmd.Name, args: st.words[1:], c: inner, in: in, assigns: cmd.Assigns})
}

// peel removes wrappers from the front of the words until the command that
// runs is found, or the chain is too long to follow.
func (b *builder) peel(fields []field, c ctx) unwrapped {
	st := unwrapped{words: fields, chain: chainCopy(c.chain), wopts: optsCopy(c.wopts)}
	for len(st.words) > 0 && !st.words[0].dyn && !st.words[0].glob {
		if len(st.chain) >= b.lim.MaxWrapperChain {
			st.dynamic = true
			b.note(noteWrapperChain)
			break
		}
		rest, label, ok := b.unwrapOne(baseName(st.words[0].text), st.words[1:], &st)
		if !ok {
			break
		}
		st.chain = append(st.chain, label)
		st.words = rest
	}
	return st
}

// buildCommand assembles the Command for the words that are left after
// unwrapping, and notes why the command word could not be resolved.
func (b *builder) buildCommand(st *unwrapped, in cmdInput) Command {
	cmd := Command{
		Wrappers: st.chain, WrapperOpts: st.wopts, Redirects: in.redirs, StdinArgs: st.stdinArgs, Dynamic: st.dynamic, Raw: in.raw, Dirs: st.dirs, DirDynamic: st.dirDynamic,
		Assigns: append(append([]string(nil), in.assigns.texts...), st.assigns...), UnknownAssigns: in.assigns.unknown,
	}
	b.nameCommand(&cmd, st.words[0])
	for i, f := range st.words[1:] {
		cmd.Args = append(cmd.Args, f.text)
		if f.dyn {
			cmd.DynamicArgs = append(cmd.DynamicArgs, i)
		}
		if f.glob {
			cmd.GlobArgs = append(cmd.GlobArgs, i)
		}
	}
	cmd.Dynamic = cmd.Dynamic || unknownTarget(in.redirs)
	return cmd
}

// nameCommand sets Name and Path from the command word, or marks the command
// Dynamic when the word names no program that can be resolved.
func (b *builder) nameCommand(cmd *Command, word field) {
	name := baseName(word.text)
	switch {
	case word.dyn || word.glob:
		cmd.Dynamic = true
		b.note(noteCommandWordDynamic)
	case name == "":
		// An empty word, or one that is only slashes, names no program.
		cmd.Dynamic = true
		b.note(noteCommandWordEmpty)
	default:
		cmd.Path, cmd.Name = word.text, name
	}
}

// baseName returns the last path element of a command word.
func baseName(p string) string {
	p = strings.TrimRight(p, "/")
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}

func joinTexts(fs []field) string {
	parts := make([]string, len(fs))
	for i, f := range fs {
		parts[i] = f.text
	}
	return strings.Join(parts, " ")
}

func anyDynamic(fs []field) bool {
	for _, f := range fs {
		if f.dyn || f.glob {
			return true
		}
	}
	return false
}

// child returns the context for code that runs in another process: it sees
// only the exported environment, which this analysis does not track, so every
// variable is unknown there.
func child(c ctx, label string) ctx {
	c.chain = appendChain(c.chain, label)
	c.sc = newScope(nil, true)
	c.cond = 0
	return c
}
