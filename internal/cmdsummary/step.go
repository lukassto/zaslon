package cmdsummary

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/lukassto/zaslon/internal/shell"
)

// add summarises one simple command and the redirects it carries.
func (r *run) add(c *shell.Command) {
	if r.disp(c.Name) == "" {
		r.push(step{text: r.text("dynamic"), weight: Notable})
		return
	}
	cl := r.newCall(c)
	switch {
	case r.isFilter(cl):
		r.addFilter(cl)
	case c.Interpreter != "" && c.Code != "":
		r.addScript(cl)
	case r.isPipeSink(cl):
		r.push(step{text: joinWords(cl.sudo, r.text("pipes_into", "program", cl.prog)), weight: Danger})
	default:
		r.push(step{text: r.commandText(cl), weight: r.weightOf(cl)})
	}
	r.addRedirects(c)
}

// isFilter says the command only selects or counts the output of the one
// before it in a pipe and holds no switch-off word.
func (r *run) isFilter(cl *call) bool {
	return cl.c.Position > 0 && slices.Contains(r.d.FilterPrograms, cl.prog) && len(cl.bypass)+len(cl.env) == 0
}

// isPipeSink says the command runs what the pipe feeds it as a script.
func (r *run) isPipeSink(cl *call) bool {
	return cl.c.Position > 0 && slices.Contains(r.d.PipeSinks, cl.prog) && len(cl.p.operands) == 0 && cl.c.Code == ""
}

// commandText summarises an ordinary command: its lead words, then what it
// works on.
func (r *run) commandText(cl *call) string {
	return joinWords(cl.lead, r.tail(cl))
}

func (r *run) tail(cl *call) string {
	if r.isNetwork(cl.prog) {
		if hosts := r.hosts(cl.prog, cl.c.Args); len(hosts) > 0 {
			return r.hostsText(cl, hosts)
		}
	}
	switch {
	case cl.p.message != "":
		return r.quoted(cl.p.message)
	case slices.Contains(r.d.CountOperands, cl.key):
		return r.countOperands(cl.p)
	case r.hasSubcommand(cl.prog):
		return r.subcommandTail(cl)
	}
	return joinWords(r.shownFlags(cl, r.d.Limits.FlagsShown-len(cl.bypass)), r.operandPhrase(cl.p.operands, "count.files"))
}

// hostsText names the hosts a network program talks to, and says when data
// goes out. The flags are left out.
func (r *run) hostsText(cl *call, hosts []string) string {
	text := strings.Join(hosts, ", ")
	if r.hasUpload(cl.p.flags) {
		return r.text("upload", "hosts", text)
	}
	return text
}

// subcommandTail shows the operands of a program with subcommands. Its flags
// are left out, except for a dangerous step, where "git clean -fdx" must not
// read as "git clean".
func (r *run) subcommandTail(cl *call) string {
	flags := ""
	if r.weightOf(cl) == Danger {
		flags = r.shownFlags(cl, r.d.Limits.FlagsShown)
	}
	return joinWords(flags, r.operandPhrase(cl.p.operands, "count.paths"))
}

// shownFlags lists up to room flags that are not part of the lead already and
// do not give a message.
func (r *run) shownFlags(cl *call, room int) string {
	var shown []string
	for _, f := range cl.p.flags {
		if _, _, isMsg := r.messageFlag(cl.key, f); !isMsg && !slices.Contains(cl.bypass, f) {
			shown = append(shown, r.short(f))
		}
	}
	return strings.Join(shown[:min(len(shown), max(room, 0))], " ")
}

// quoted shows a message in quotes, cut at a word.
func (r *run) quoted(msg string) string {
	msg = r.disp(msg)
	limit := r.d.Limits.MessageRunes
	if utf8.RuneCountInString(msg) > limit {
		rs := []rune(msg)
		cut := string(rs[:limit])
		if i := strings.LastIndex(cut, " "); rs[limit] != ' ' && i > limit/2 {
			cut = cut[:i+1]
		}
		msg = cut + ellipsis
	}
	return `"` + msg + `"`
}

// countOperands shows "all" for the words that mean everything, else the
// operands.
func (r *run) countOperands(p parsed) string {
	if slices.ContainsFunc(append(slices.Clone(p.flags), p.operands...), func(w string) bool { return slices.Contains(r.d.AddAllWords, w) }) {
		return r.text("all")
	}
	return r.operandPhrase(p.operands, "count.paths")
}

// operandPhrase lists a few short operands and counts more of them.
func (r *run) operandPhrase(ops []string, countID string) string {
	if len(ops) == 0 {
		return ""
	}
	if len(ops) <= r.d.Limits.OperandsListed {
		shown := make([]string, len(ops))
		for i, o := range ops {
			shown[i] = r.short(o)
		}
		if joined := strings.Join(shown, " "); len(ops) == 1 || utf8.RuneCountInString(joined) <= r.d.Limits.OperandsListedRunes {
			return joined
		}
	}
	return r.text(countID, "n", strconv.Itoa(len(ops)))
}

// addFilter merges output filters of one pipeline into one step.
func (r *run) addFilter(cl *call) {
	for i := range r.steps {
		st := &r.steps[i]
		if len(st.filters) > 0 && st.pipeline == cl.c.Pipeline {
			if !slices.Contains(st.filters, cl.prog) {
				st.filters = append(st.filters, cl.prog)
				st.text = r.text("filtered", "programs", strings.Join(st.filters, ", "))
			}
			return
		}
	}
	r.push(step{filters: []string{cl.prog}, pipeline: cl.c.Pipeline, text: r.text("filtered", "programs", cl.prog)})
}

// addRedirects adds a step for a file that the command writes. Output
// plumbing (>/dev/null, 2>&1) is not a file and is left out.
func (r *run) addRedirects(c *shell.Command) {
	var targets []string
	for _, rd := range c.Redirects {
		if !slices.Contains(r.d.WriteRedirects, rd.Op) || rd.Target == "" || rd.IsDescriptor() || slices.Contains(r.d.QuietTargets, rd.Target) {
			continue
		}
		if t := r.short(rd.Target); !slices.Contains(targets, t) {
			targets = append(targets, t)
		}
	}
	for _, t := range targets {
		r.push(step{text: r.text("writes", "path", t), weight: r.pathWeight(t, true)})
	}
}
