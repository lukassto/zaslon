package cmdsummary

import (
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
)

// parsed is the split of the arguments of one command.
type parsed struct {
	sub      string
	flags    []string
	operands []string
	message  string
}

// call is one command with everything the steps need.
type call struct {
	c    *shell.Command
	prog string
	// key is "program subcommand", or the program alone.
	key string
	p   parsed
	// sudo is the elevating wrapper words, "" for none.
	sudo string
	// bypass are the switch-off flags as written, env the switch-off
	// environment variables as NAME=value.
	bypass []string
	env    []string
	// lead is the words that stand first in the step.
	lead string
}

func (r *run) newCall(c *shell.Command) *call {
	cl := &call{c: c, prog: strings.ToLower(c.Name)}
	cl.p = r.parse(cl.prog, c.Args)
	cl.key = cl.prog
	if cl.p.sub != "" {
		cl.key = cl.prog + " " + cl.p.sub
	}
	cl.sudo = r.elevation(c)
	cl.bypass = r.bypassFlags(cl)
	cl.env = r.bypassEnv(c)
	cl.lead = joinWords(strings.Join(cl.env, " "), cl.sudo, r.disp(c.Name), cl.p.sub, strings.Join(cl.bypass, " "))
	return cl
}

// elevation returns the wrappers that raise the rights of the command, such as
// sudo.
func (r *run) elevation(c *shell.Command) string {
	var out []string
	for _, w := range c.Wrappers {
		name, _, _ := strings.Cut(strings.ToLower(w), " ")
		if slices.Contains(r.d.ElevatingWrappers, name) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return strings.Join(out, " ")
}

// bypassEnv returns the prefix assignments that switch a check off.
func (r *run) bypassEnv(c *shell.Command) []string {
	var env []string
	for _, a := range c.Assigns {
		name, value, ok := strings.Cut(a, "=")
		if ok && slices.Contains(r.d.Bypass.Env, name) {
			env = append(env, name+"="+cutRunes(r.disp(value), r.d.Limits.EnvValueRunes))
		}
	}
	return env
}

func isFlag(a string) bool { return len(a) > 1 && a[0] == '-' && a != "--" }

// isCluster reports a short flag group such as -qn.
func isCluster(a string) bool {
	if len(a) < 3 || a[0] != '-' || a[1] == '-' {
		return false
	}
	return !strings.ContainsFunc(a[1:], func(c rune) bool { return !isLetter(c) })
}

// hasSubcommand says the program takes a subcommand.
func (r *run) hasSubcommand(prog string) bool {
	return slices.Contains(r.d.SubcommandPrograms, prog)
}

// takesValue says a flag takes the next word as its value. The "*" entry of the
// table is for programs with subcommands only: for any other program the table
// says nothing unless the program has an entry of its own.
func (r *run) takesValue(prog, flag string) bool {
	if strings.Contains(flag, "=") {
		return false
	}
	if r.hasSubcommand(prog) && slices.Contains(r.d.ValueFlags["*"], flag) {
		return true
	}
	return slices.Contains(r.d.ValueFlags[prog], flag)
}

// flagTakesValue also covers a cluster whose last letter takes a value (-qm).
func (r *run) flagTakesValue(prog, a string) bool {
	if !r.hasSubcommand(prog) && r.d.ValueFlags[prog] == nil {
		return false
	}
	return r.takesValue(prog, a) || (isCluster(a) && r.takesValue(prog, "-"+a[len(a)-1:]))
}

// parse splits arguments into the subcommand, flags and operands.
func (r *run) parse(prog string, args []string) parsed {
	var p parsed
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
		case !isFlag(a):
			if r.hasSubcommand(prog) && p.sub == "" {
				p.sub = a
			} else {
				p.operands = append(p.operands, a)
			}
		default:
			p.flags = append(p.flags, a)
			if r.takeMessage(&p, prog, a, args, i) || r.flagTakesValue(prog, a) {
				i++
			}
		}
	}
	return p
}

// takeMessage records the message of a command such as git commit -m. It
// reports that the next word was used.
func (r *run) takeMessage(p *parsed, prog, a string, args []string, i int) bool {
	if p.message != "" || p.sub == "" {
		return false
	}
	v, takes, ok := r.messageFlag(prog+" "+p.sub, a)
	switch {
	case !ok:
		return false
	case takes && i+1 < len(args):
		p.message = args[i+1]
		return true
	}
	p.message = v
	return false
}

// messageFlag recognises the flag that gives the message of a command, such as
// git commit -m, -qm and --message=x. takes says the next word is the message.
func (r *run) messageFlag(key, a string) (value string, takes, ok bool) {
	for _, f := range r.d.MessageFlags[key] {
		switch {
		case a == f:
			return "", true, true
		case strings.HasPrefix(f, "--") && strings.HasPrefix(a, f+"="):
			return a[len(f)+1:], false, true
		case len(f) == 2 && isCluster(a) && a[len(a)-1] == f[1]:
			return "", true, true
		}
	}
	return "", false, false
}

// bypassFlags finds the flags of the command that switch a check off or make
// it destructive, as they should be shown.
func (r *run) bypassFlags(cl *call) []string {
	var want []string
	for _, k := range []string{"*", cl.prog, cl.key} {
		want = append(want, r.d.Bypass.Flags[k]...)
	}
	var out []string
	for _, a := range cl.p.flags {
		for _, f := range want {
			if shown := matchBypass(a, f); shown != "" && !slices.Contains(out, shown) {
				out = append(out, shown)
			}
		}
	}
	return out
}

// matchBypass returns the flag a as it should be shown when it is the table
// flag f, or "". A short letter of the table also matches inside a cluster.
func matchBypass(a, f string) string {
	switch {
	case a == f, strings.HasPrefix(f, "--") && strings.HasPrefix(a, f+"="):
		return a
	case len(f) == 2 && f[1] != '-' && isCluster(a) && strings.ContainsRune(a[1:], rune(f[1])):
		return a
	}
	return ""
}
