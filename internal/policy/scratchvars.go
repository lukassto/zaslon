package policy

import (
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
)

// mktempFlags are the options of a fresh scratch directory or file that leave
// its place to the temp directory: -d, -q and -u, and -t, which takes a prefix
// that is placed below the temp directory.
var mktempFlags = []string{"-d", "-q", "-u", "-t"}

// scratchNames lists the variables that hold a fresh temp path at the command
// with the given index: the variable was set once on the line to the output of
// a plain mktemp that ran before this command, and nothing else on the line
// can change it. Both rm -rf "$tmp" and rm -rf $tmp then remove something the
// script created a moment ago.
func scratchNames(an *shell.Analysis, index int) []string {
	var out []string
	for _, c := range an.Captures {
		if c.Sole && c.Index < index && c.Index < len(an.Commands) && freshMktemp(&an.Commands[c.Index]) {
			out = append(out, c.Name)
		}
	}
	return out
}

// freshMktemp reports a mktemp call that names no directory of its own. A
// template without -t, an option such as -p or --tmpdir and a word that is not
// known place the result somewhere else, which this check does not vouch for.
func freshMktemp(c *shell.Command) bool {
	if c.Name != "mktemp" || c.Dynamic || len(c.DynamicArgs) > 0 || len(c.GlobArgs) > 0 {
		return false
	}
	prefixed, operands := false, 0
	for _, a := range c.Args {
		switch {
		case a == "-t":
			prefixed = true
		case strings.HasPrefix(a, "-"):
			if !slices.Contains(mktempFlags, a) {
				return false
			}
		default:
			operands++
			if strings.Contains(a, "/") {
				return false
			}
		}
	}
	return operands == 0 || (prefixed && operands == 1)
}

// isScratchVar reports an operand that is exactly one scratch variable. A
// suffix is not covered: "$tmp"/* is /* when mktemp failed and the variable is
// empty.
func (e *pathEnv) isScratchVar(val string) bool {
	val = unquote(val)
	for _, n := range e.scratchVars {
		if val == "$"+n || val == "${"+n+"}" {
			return true
		}
	}
	return false
}
