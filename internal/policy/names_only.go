package policy

import (
	"regexp"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
)

// NamesOnly is the data of [AccessFile.NamesOnly].
type NamesOnly struct {
	Sources     []string            `yaml:"sources"`
	PassThrough map[string][]string `yaml:"pass_through"`
}

// anyFlag in a pass-through list allows every flag of that command.
const anyFlag = "*"

// namesOnly reports whether the unit is the source of a pipeline that prints
// variable names and no value: the unit lists the environment, only filters
// that cannot write sit between, and the last stage provably cuts every line
// at its first equals sign. Anything unusual, a redirect, a dynamic word, an
// extra command in the same stage, returns false, so the listing is judged as
// a dump.
//
// A last stage that drops the lines without an equals sign (cut -s, sed -n
// with p, an awk condition, grep -o with the equals sign) is accepted alone.
// One that keeps them, so that a continuation line of a multi-line value would
// be printed whole, needs a grep right after the source that keeps only lines
// that start with a literal name prefix. Then such a line is printed only when
// it starts with that prefix itself, which stays a known gap.
func (d *accessData) namesOnly(an *shell.Analysis, index int) bool {
	pl := pipelineFrom(an, index)
	if len(pl) < 2 || !d.namesStages(an, pl) {
		return false
	}
	switch stripsToNames(&an.Commands[pl[len(pl)-1]]) {
	case stripDrops:
		return true
	case stripKeeps:
		return len(pl) >= 3 && prefixFilter(&an.Commands[pl[1]])
	case stripNone:
	}
	return false
}

// namesStages checks the stages before the last one: plain commands, an
// environment listing first and only pass-through filters after it.
func (d *accessData) namesStages(an *shell.Analysis, pl []int) bool {
	for j, idx := range pl {
		c := &an.Commands[idx]
		if c.Position != j || !plainStage(c, d.f.HarmlessPaths) {
			return false
		}
	}
	src := &an.Commands[pl[0]]
	if len(src.Args) > 0 || !slices.Contains(d.f.NamesOnly.Sources, lowerBase(src.Name)) {
		return false
	}
	for _, idx := range pl[1 : len(pl)-1] {
		if !d.passThrough(&an.Commands[idx]) {
			return false
		}
	}
	return true
}

// pipelineFrom returns the pipeline that starts with the command, or nil.
func pipelineFrom(an *shell.Analysis, index int) []int {
	for _, pl := range an.Pipelines {
		if len(pl) > 0 && pl[0] == index {
			return pl
		}
	}
	return nil
}

// plainStage reports a command that is fully known and sends its output
// nowhere but the pipe: no wrapper, no dynamic or glob word and no redirect
// except a write to a harmless device. An awk program counts as code of the
// command, so the strip shape checks its text, see [awkStrips].
func plainStage(c *shell.Command, harmless []string) bool {
	if c.Dynamic || len(c.DynamicArgs) > 0 || len(c.GlobArgs) > 0 || len(c.Wrappers) > 0 || c.StdinArgs {
		return false
	}
	return slices.IndexFunc(c.Redirects, func(r shell.Redirect) bool { return !harmlessWrite(r, harmless) }) < 0
}

// harmlessWrite reports a redirect that writes to a device such as /dev/null.
func harmlessWrite(r shell.Redirect, harmless []string) bool {
	return (r.Op == ">" || r.Op == ">>" || r.Op == ">&") && slices.Contains(harmless, r.Target)
}

func (d *accessData) passThrough(c *shell.Command) bool {
	flags, ok := d.f.NamesOnly.PassThrough[lowerBase(c.Name)]
	if !ok {
		return false
	}
	if slices.Contains(flags, anyFlag) {
		return true
	}
	for _, a := range c.Args {
		if strings.HasPrefix(a, "-") && !slices.Contains(flags, a) {
			return false
		}
	}
	return true
}

var (
	sedStripScript = regexp.MustCompile(`^s/=\.\*\$?//([gp]{0,2})$`)
	awkKeepScript  = regexp.MustCompile(`^\{ *print +\$1 *;? *\}$`)
	awkDropScript  = regexp.MustCompile(`^(NF *> *1|NF *>= *2|/=/) *\{ *print +\$1 *;? *\}$`)
	grepKeepExpr   = regexp.MustCompile(`^\^\[\^=\][*+]$`)
	grepDropExpr   = regexp.MustCompile(`^\^(\[\^=\]|\[A-Za-z_\]\[A-Za-z0-9_\])\*=$`)
	namePrefixExpr = regexp.MustCompile(`^\^(\([A-Za-z0-9_]+(\|[A-Za-z0-9_]+)*\))?[A-Za-z0-9_]+$`)
)

// strip says what the last stage of a pipeline does with a line.
type strip int

const (
	// stripNone is a command that is no known strip shape.
	stripNone strip = iota
	// stripKeeps cuts a line at its first equals sign and prints a line
	// without one whole.
	stripKeeps
	// stripDrops cuts a line at its first equals sign and prints nothing for a
	// line without one.
	stripDrops
)

// stripsToNames classifies a command by what it prints for every input line.
func stripsToNames(c *shell.Command) strip {
	switch lowerBase(c.Name) {
	case "sed":
		return sedStrips(c.Args)
	case "cut":
		return cutStrips(c.Args)
	case "awk", "gawk", "mawk", "nawk":
		return awkStrips(c.Args)
	case "grep":
		return grepStrips(c.Args)
	}
	return stripNone
}

// sedStrips accepts one s/=.*// script, given as the operand or after -e, and
// no file. With -n and the p flag only the lines that changed are printed.
func sedStrips(args []string) strip {
	script, quiet, ok := sedScript(args)
	m := sedStripScript.FindStringSubmatch(script)
	switch {
	case !ok || m == nil:
		return stripNone
	case quiet && strings.Contains(m[1], "p"):
		return stripDrops
	case quiet:
		// -n without p prints nothing, which no caller has a use for.
		return stripNone
	}
	return stripKeeps
}

// sedScript returns the single script of a sed command line and whether -n was
// given. It fails on any other flag, a second script or a file.
func sedScript(args []string) (script string, quiet, ok bool) {
	n := 0
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "-E", "-r", "-u":
		case "-n":
			quiet = true
		case "-e":
			if i+1 >= len(args) {
				return "", false, false
			}
			i++
			script, n = args[i], n+1
		default:
			if strings.HasPrefix(a, "-") {
				return "", false, false
			}
			script, n = a, n+1
		}
	}
	return script, quiet, n == 1
}

// cutOption is one accepted option of cut: kind d is the delimiter "=", kind f
// the field 1 and kind s a flag that only drops lines.
type cutOption struct{ kind, value string }

// cutJoinedKind returns the kind of an option that carries its value in the
// same word, or "".
func cutJoinedKind(a string) string {
	switch a {
	case "-d=", "--delimiter==":
		return "d"
	case "-f1", "--fields=1":
		return "f"
	case "-s", "--only-delimited":
		return "s"
	}
	return ""
}

// cutSplitOption returns the kind and the only accepted value of an option
// whose value is the next word.
func cutSplitOption(a string) (cutOption, bool) {
	switch a {
	case "-d", "--delimiter":
		return cutOption{"d", "="}, true
	case "-f", "--fields":
		return cutOption{"f", "1"}, true
	}
	return cutOption{}, false
}

// cutStrips accepts exactly the delimiter "=" and the field 1, each once and in
// any order, with -s allowed, and no file. -s drops the lines without "=".
func cutStrips(args []string) strip {
	count := map[string]int{}
	for i := 0; i < len(args); i++ {
		if kind := cutJoinedKind(args[i]); kind != "" {
			count[kind]++
			continue
		}
		opt, ok := cutSplitOption(args[i])
		if !ok || i+1 >= len(args) || args[i+1] != opt.value {
			return stripNone
		}
		i++
		count[opt.kind]++
	}
	switch {
	case count["d"] != 1 || count["f"] != 1 || count["s"] > 1:
		return stripNone
	case count["s"] == 1:
		return stripDrops
	}
	return stripKeeps
}

// awkStrips accepts -F= and the program {print $1}, or the same behind a
// condition that needs an equals sign, nothing else.
func awkStrips(args []string) strip {
	var prog string
	switch {
	case len(args) == 2 && args[0] == "-F=":
		prog = args[1]
	case len(args) == 3 && args[0] == "-F" && args[1] == "=":
		prog = args[2]
	default:
		return stripNone
	}
	switch {
	case awkKeepScript.MatchString(prog):
		return stripKeeps
	case awkDropScript.MatchString(prog):
		return stripDrops
	}
	return stripNone
}

// grepStrips accepts -o with an expression that cuts at the first equals sign
// and no file. An expression that ends in the equals sign drops the other lines.
func grepStrips(args []string) strip {
	only, exprs, out := false, 0, stripNone
	for _, a := range args {
		switch a {
		case "-o", "--only-matching", "-oE", "-Eo":
			only = true
		case "-E":
		default:
			if strings.HasPrefix(a, "-") {
				return stripNone
			}
			exprs++
			out = grepExprKind(a)
		}
	}
	if !only || exprs != 1 {
		return stripNone
	}
	return out
}

// grepExprKind classifies an expression that cuts at the first equals sign.
func grepExprKind(expr string) strip {
	switch {
	case grepKeepExpr.MatchString(expr):
		return stripKeeps
	case grepDropExpr.MatchString(expr):
		return stripDrops
	}
	return stripNone
}

// prefixFilter reports a grep that keeps only lines that start with a literal
// variable name prefix, such as ^UV_ or ^(UV|PIP)_. It takes no other flag
// than -i, -E, -s and -e, so it neither inverts, adds context nor reads a file.
func prefixFilter(c *shell.Command) bool {
	if lowerBase(c.Name) != "grep" {
		return false
	}
	pat, n := "", 0
	for i := 0; i < len(c.Args); i++ {
		switch a := c.Args[i]; a {
		case "-i", "-E", "-s", "--ignore-case", "--extended-regexp":
		case "-e":
			if i+1 >= len(c.Args) {
				return false
			}
			i++
			pat, n = c.Args[i], n+1
		default:
			if strings.HasPrefix(a, "-") {
				return false
			}
			pat, n = a, n+1
		}
	}
	return n == 1 && namePrefixExpr.MatchString(pat)
}
