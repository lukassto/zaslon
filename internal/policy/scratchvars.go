package policy

import (
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
)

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
	if !staticCall(c, "mktemp") {
		return false
	}
	prefixed, operands := false, 0
	for _, a := range c.Args {
		if !mktempArgOK(a) {
			return false
		}
		switch {
		case a == "-t":
			prefixed = true
		case !strings.HasPrefix(a, "-"):
			operands++
		}
	}
	return operands == 0 || (prefixed && operands == 1)
}

// staticCall reports a call of the named command whose words are all known.
func staticCall(c *shell.Command, name string) bool {
	return c.Name == name && !c.Dynamic && len(c.DynamicArgs) == 0 && len(c.GlobArgs) == 0
}

// mktempArgOK accepts a flag that leaves the place to the temp directory, -t
// (which takes a prefix placed below it) and a template without a slash.
func mktempArgOK(a string) bool {
	if strings.HasPrefix(a, "-") {
		return a == "-t" || leavesPlaceToTemp(a)
	}
	return !strings.Contains(a, "/")
}

// leavesPlaceToTemp reports the options of a fresh scratch directory or file
// that leave its place to the temp directory: -d, -q and -u.
func leavesPlaceToTemp(flag string) bool {
	switch flag {
	case "-d", "-q", "-u":
		return true
	}
	return false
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
