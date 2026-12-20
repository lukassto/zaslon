package policy

import (
	"path"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
	"github.com/lukassto/zaslon/internal/slashpath"
	"github.com/lukassto/zaslon/internal/taint"
)

// Footprint is where a call works and what it touches: the working directories
// and every path the call reads or writes. The call is judged by the same path
// facts the rules use, so a rule and a footprint never disagree about a path.
// Each place is listed in every form the guard checks: as written and with
// links resolved.
//
// Known is false whenever the footprint cannot be trusted to be complete: a
// command line that does not parse or is obscured, a command, argument,
// redirect or directory that is only known at run time, interpreter code, which
// can open any file, a path that is relative without a known working directory,
// and a call that is over a limit. A caller that needs the strict side treats
// an unknown footprint as "anywhere".
//
// The remaining fields say whether the call may reach the guard itself. They
// are filled even when Known is false, because a session release has no path
// check and still must not lower such a call:
//   - Commands are the lower case base names of every command that runs, after
//     wrappers are removed, so `env -u X /usr/bin/zaslon` is "zaslon".
//   - ComputedWord says some command word is only known at run time, or the
//     command line does not parse, so any command could run.
//   - Texts are the command line and the code of every interpreter one-liner,
//     for a caller that looks for words in a call whose arguments are computed.
//   - Computed says some argument, redirect or code is not a literal.
//   - InlineCode says a command runs code given on its command line, which can
//     build any word, so its text proves nothing.
//   - Touched are the literal paths the call reads or writes, in the same forms
//     as Places but without the working directories. It is filled even when
//     Known is false, because a caller that only wants to remember what a call
//     named gets everything the guard could read. Paths that only resolve at
//     run time are missing from it, which is what Known=false says.
//   - GuardRule says a rule of the selfprotect or selfdisable packs matched at
//     any severity, or the list of matched rules was cut.
type Footprint struct {
	Known        bool
	Places       [][]string
	Commands     []string
	ComputedWord bool
	Computed     bool
	InlineCode   bool
	Texts        []string
	Touched      [][]string
	GuardRule    bool
}

// Footprint returns the footprint of a call. It never panics: an internal
// failure gives an unknown footprint.
func (e *Engine) Footprint(c Call) (fp Footprint) {
	defer func() {
		if recover() != nil {
			fp = Footprint{}
		}
	}()
	b := footprintBuilder{known: true}
	b.guardRule = e.matchedGuardRule(c)
	// The quick reject leaves out the analysis of command lines no rule can
	// match, which is right for a verdict but would hide their paths here.
	full := *e
	full.quick = &quickReject{}
	units := full.units(&c)
	defer releaseProbes(units)
	for _, u := range units {
		b.add(u)
	}
	fp = Footprint{
		Commands: b.commands, ComputedWord: b.computedWord, Computed: b.computed, InlineCode: b.inline, Texts: b.texts, Touched: b.touched, GuardRule: b.guardRule,
	}
	if b.known {
		fp.Known, fp.Places = true, b.places
	}
	return fp
}

// Rule id prefixes of the packs that protect the guard itself.
const (
	selfProtectPrefix = "selfprotect."
	selfDisablePrefix = "selfdisable."
)

func isGuardPackRule(id string) bool {
	return strings.HasPrefix(id, selfProtectPrefix) || strings.HasPrefix(id, selfDisablePrefix)
}

// matchedGuardRule says whether a rule of a guard pack matched the call at any
// severity. A trace that was cut may have lost such a rule, so it counts.
func (e *Engine) matchedGuardRule(c Call) bool {
	d := e.decide(&c, taint.State{}, false)
	for _, st := range d.Trace {
		if st.RuleID == "trace.truncated" {
			return true
		}
		if st.Matched && isGuardPackRule(st.RuleID) {
			return true
		}
	}
	return false
}

// footprintBuilder collects the places of the units of one call.
type footprintBuilder struct {
	known        bool
	places       [][]string
	commands     []string
	computedWord bool
	computed     bool
	inline       bool
	texts        []string
	touched      [][]string
	guardRule    bool
}

func (b *footprintBuilder) add(u *unit) {
	switch u.kind {
	case unitOversize:
		b.known, b.computedWord, b.computed = false, true, true
		return
	case unitShell:
		b.shellLine(u)
	case unitCommand:
		b.command(u)
	case unitFile, unitURL, unitInput:
	}
	b.workDirs(u.env)
	if u.kind == unitFile {
		b.paths(u)
	}
}

// shellLine marks what a whole command line hides from the path facts.
func (b *footprintBuilder) shellLine(u *unit) {
	if u.an.Unparseable || u.an.Dynamic || u.an.Obscured {
		b.known, b.computed = false, true
	}
	if u.an.Unparseable || u.an.Obscured {
		b.computedWord = true
	}
	b.texts = append(b.texts, u.call.Command)
}

// command marks what a single command hides from the path facts.
func (b *footprintBuilder) command(u *unit) {
	c := u.cmd
	b.names(c)
	if c.Dynamic || c.DirDynamic || len(c.DynamicArgs) > 0 || c.Name == "" || c.Interpreter != "" || c.Code != "" {
		b.known = false
		// What the command does name literally is still worth remembering.
		b.touchAll(u)
		return
	}
	b.paths(u)
}

// names records what a command runs, for the guard checks.
func (b *footprintBuilder) names(c *shell.Command) {
	if c.Name == "" || c.Dynamic {
		b.computedWord = true
	} else {
		b.commands = append(b.commands, strings.TrimSuffix(strings.ToLower(c.Name), ".exe"))
	}
	if c.Path != "" {
		b.commands = append(b.commands, strings.TrimSuffix(strings.ToLower(path.Base(c.Path)), ".exe"))
	}
	if len(c.DynamicArgs) > 0 || c.DirDynamic || c.Code != "" || c.Interpreter != "" {
		b.computed = true
	}
	if c.Code != "" {
		b.texts = append(b.texts, c.Code)
		b.inline = true
	}
}

// workDirs adds the directories the unit may work in. The directory of the
// call must be known: a call without one has no footprint.
func (b *footprintBuilder) workDirs(env *pathEnv) {
	if env.dirUnknown {
		b.known = false
	}
	dirs := env.workDirs()
	if len(dirs) == 0 {
		b.known = false
	}
	for _, d := range dirs {
		b.place(env, d)
	}
}

// paths adds what the unit reads or writes. The rules skip the arguments of
// commands that only name a file without opening it (ls, echo), because no
// guard rule cares. A release does: `ls /etc` is a call about /etc.
func (b *footprintBuilder) paths(u *unit) {
	for _, p := range b.accessPaths(u) {
		b.touch(u.env, p)
		b.place(u.env, p)
	}
}

// touchAll remembers the literal paths of a unit whose footprint is unknown.
func (b *footprintBuilder) touchAll(u *unit) {
	for _, p := range b.accessPaths(u) {
		b.touch(u.env, p)
	}
}

// accessPaths lists what a unit reads or writes, argument paths included.
func (b *footprintBuilder) accessPaths(u *unit) []string {
	accs := u.accesses()
	if u.kind == unitCommand {
		name := strings.TrimSuffix(strings.ToLower(u.cmd.Name), ".exe")
		accs = append(slices.Clone(accs), argAccesses(u.cmd, name, u.data, u.cfg.Limits.MaxPathBytes)...)
	}
	out := make([]string, 0, len(accs))
	for _, a := range accs {
		out = append(out, a.path)
	}
	return out
}

// touch remembers a literal path the unit reads or writes. A path that is
// only known at run time, or that stays relative, is left out: place marks the
// footprint unknown for it.
func (b *footprintBuilder) touch(env *pathEnv, p string) {
	forms := env.variants(p)
	if len(forms) == 0 || strings.ContainsAny(p, "$`") || slices.ContainsFunc(forms, func(f string) bool { return !slashpath.Rooted(f) }) {
		return
	}
	if !slices.ContainsFunc(b.touched, func(o []string) bool { return slices.Equal(o, forms) }) {
		b.touched = append(b.touched, forms)
	}
}

// place adds one path in all its forms. A path that only resolves at run time
// (a variable, a substitution) or that is not absolute after resolution makes
// the footprint unknown.
func (b *footprintBuilder) place(env *pathEnv, p string) {
	forms := env.variants(p)
	if len(forms) == 0 || strings.ContainsAny(p, "$`") {
		b.known = false
		return
	}
	if !slices.ContainsFunc(forms, func(f string) bool { return !slashpath.Rooted(f) }) {
		if !slices.ContainsFunc(b.places, func(o []string) bool { return slices.Equal(o, forms) }) {
			b.places = append(b.places, forms)
		}
		return
	}
	b.known = false
}
