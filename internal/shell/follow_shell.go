package shell

import "strings"

// shellScan is the result of reading the options of a shell.
type shellScan struct {
	// next is the index of the first operand.
	next int
	// cflag is set when -c was among the options.
	cflag bool
	// dynamic is set when an option could not be resolved.
	dynamic bool
}

// scanShellOpts reads the options of a shell up to its first operand.
func scanShellOpts(args []field, withArg nameSet) shellScan {
	var sc shellScan
	for sc.next < len(args) {
		f := args[sc.next]
		if f.dyn {
			sc.dynamic = true
			return sc
		}
		adv, isC, stop := shellOpt(f.text, withArg)
		sc.next += adv
		sc.cflag = sc.cflag || isC
		if stop {
			return sc
		}
	}
	return sc
}

// shellOpt classifies one word of a shell command line. It returns how many
// words it takes, whether it is a cluster with -c, and whether the options end
// here.
func shellOpt(t string, withArg nameSet) (adv int, cflag, stop bool) {
	switch {
	case t == "--":
		return 1, false, true
	case withArg[t]:
		return 2, false, false
	case len(t) > 1 && (t[0] == '-' || t[0] == '+'):
		return 1, t[0] == '-' && !strings.HasPrefix(t, "--") && strings.Contains(t, "c"), false
	}
	return 0, false, true
}

// followShell parses the string given to "bash -c", or the script fed to a
// shell on standard input through a heredoc or here-string.
func (b *builder) followShell(fc *followCall) {
	sc := scanShellOpts(fc.args, b.cfg.cmds.shellOpts)
	switch {
	case sc.dynamic:
		b.markDynamic(fc.idx, noteShellOperand)
	case sc.cflag && sc.next < len(fc.args):
		b.shellString(fc, fc.args[sc.next])
	case sc.cflag:
		// bash -c without a string runs nothing.
	case sc.next >= len(fc.args):
		b.followStdinScript(fc)
		b.followPipedScript(fc)
	}
}

// followPipedScript analyses a script that a literal source writes into a
// shell: "echo 'rm -rf x' | sh" or "cat <<EOF | sh". Without it the guard
// would know only that a shell runs something, not what, although the text is
// right there. A source it cannot read statically stays a plain shell at the
// end of a pipe, which other rules judge.
func (b *builder) followPipedScript(fc *followCall) {
	if readsOwnRedirect(fc.in.redirs) {
		return
	}
	src, ok := b.pipeSource(fc.idx)
	if !ok {
		return
	}
	if text, ok := literalOutput(src); ok && text != "" {
		b.runString(fc.idx, text, child(fc.c, fc.name+" stdin"), "")
	}
}

// readsOwnRedirect reports whether a command takes standard input from a
// redirect, so the pipe in front of it is not what it reads.
func readsOwnRedirect(redirs []Redirect) bool {
	for _, r := range redirs {
		if r.Op == "<" || isHereText(r.Op) {
			return true
		}
	}
	return false
}

// pipeSource returns the command that feeds the command idx through a pipe,
// when it is the previous element and its output can be known statically.
func (b *builder) pipeSource(idx int) (Command, bool) {
	cur := b.a.Commands[idx]
	pipe := b.a.Pipelines[cur.Pipeline]
	for i := 1; i < len(pipe); i++ {
		if pipe[i] != idx {
			continue
		}
		src := b.a.Commands[pipe[i-1]]
		if src.Position != cur.Position-1 || src.Dynamic || len(src.DynamicArgs) > 0 {
			return Command{}, false
		}
		return src, true
	}
	return Command{}, false
}

// literalOutput returns the text a simple echo or cat writes: the words of
// echo, or the heredoc body of cat.
func literalOutput(c Command) (string, bool) {
	switch c.Name {
	case "echo":
		return echoText(c.Args), true
	case "cat":
		if len(c.Args) > 0 {
			return "", false
		}
		for _, r := range c.Redirects {
			if isHereText(r.Op) && !r.BodyDynamic {
				return r.Body, true
			}
		}
	}
	return "", false
}

// echoText joins the words echo prints, without its leading option flags.
func echoText(args []string) string {
	var words []string
	for _, a := range args {
		if len(words) == 0 && (a == "-n" || a == "-e" || a == "-E") {
			continue
		}
		words = append(words, a)
	}
	return strings.Join(words, " ")
}

// shellString analyses the string run by "bash -c".
func (b *builder) shellString(fc *followCall, code field) {
	if code.dyn || code.glob {
		b.markDynamic(fc.idx, noteShellC)
		return
	}
	b.runString(fc.idx, code.text, child(fc.c, fc.name+" -c"), "")
}

// followStdinScript analyses a script that reaches a shell through a heredoc
// or here-string. A script that arrives through a pipe is not visible here:
// the caller sees the shell at the end of the pipeline instead.
func (b *builder) followStdinScript(fc *followCall) {
	for _, r := range fc.in.redirs {
		if r.Op != "<<" && r.Op != "<<-" && r.Op != "<<<" {
			continue
		}
		if r.BodyDynamic {
			b.markDynamic(fc.idx, noteShellStdin)
		}
		if r.Body != "" {
			b.runString(fc.idx, r.Body, child(fc.c, fc.name+" stdin"), "")
		}
	}
}
