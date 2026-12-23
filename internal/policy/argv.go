package policy

import (
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/longopts"
	"github.com/lukassto/zaslon/internal/shell"
)

// operand is one positional argument of a command.
type operand struct {
	val     string
	dynamic bool
	glob    bool
}

// parsedArgv is the argument list of a command split into positional words
// and flags. Flag values are kept by flag name.
type parsedArgv struct {
	pos   []operand
	flags map[string]string
	// seen counts how often each flag was given, a cluster such as -ff
	// counting its letter twice.
	seen map[string]int
	// unsure holds the flags that are present only as one of several
	// options an abbreviation may stand for (--de for --delete or
	// --depth). They count as given for a rule that looks for a flag and as
	// not given for a rule that exempts on a flag, so an unclear spelling
	// is never read as the safer one.
	unsure map[string]bool
}

// setFlag records a flag and its value and counts the occurrence.
func (av *parsedArgv) setFlag(name, val string) {
	av.flags[name] = val
	av.seen[name]++
	delete(av.unsure, name)
}

// setUnsureFlag records a flag that an ambiguous abbreviation may stand for.
func (av *parsedArgv) setUnsureFlag(name, val string) {
	if _, given := av.flags[name]; !given {
		av.unsure[name] = true
	}
	av.flags[name] = val
	av.seen[name]++
}

// has reports whether the flag is certainly present.
func (av *parsedArgv) has(name string) bool {
	_, ok := av.flags[name]
	return ok && !av.unsure[name]
}

// argvStyle tells the parser which flags consume the next argument and
// whether a single dash can start a long flag, as in terraform and find.
type argvStyle struct {
	valueFlags     map[string]struct{}
	singleDashLong bool
	// abbrev expands abbreviated long options of the tools that accept them.
	// Nil reads every option as written.
	abbrev *longopts.Resolver
}

func parseArgv(c *shell.Command, st argvStyle) *parsedArgv {
	av := &parsedArgv{flags: map[string]string{}, seen: map[string]int{}, unsure: map[string]bool{}}
	var ex *longopts.Session
	if !st.singleDashLong {
		ex = st.abbrev.Session(c.Name, c.Args)
	}
	rest := false
	for i := 0; i < len(c.Args); i++ {
		a := c.Args[i]
		switch {
		case rest || !isFlagToken(a):
			av.pos = append(av.pos, operand{val: a, dynamic: slices.Contains(c.DynamicArgs, i), glob: slices.Contains(c.GlobArgs, i)})
		case a == "--":
			rest = true
			av.setFlag(a, "")
		default:
			i += av.addFlag(a, c.Args[i+1:], st, flagSite{ex: ex, at: i})
		}
	}
	if c.StdinArgs {
		av.pos = append(av.pos, operand{val: stdinOperand, dynamic: true})
	}
	return av
}

// stdinOperand stands for the arguments that xargs appends from standard input.
const stdinOperand = "<stdin>"

func isFlagToken(a string) bool { return len(a) > 1 && a[0] == '-' }

// addFlag records the flag token a and returns how many following arguments
// it consumed as its value.
func (av *parsedArgv) addFlag(a string, next []string, st argvStyle, site flagSite) int {
	if strings.HasPrefix(a, "--") || st.singleDashLong {
		return av.addLong(a, next, st, site)
	}
	return av.addShort(a, next, st)
}

func (av *parsedArgv) addLong(a string, next []string, st argvStyle, site flagSite) int {
	name, val, hasVal := strings.Cut(a, "=")
	names, certain := site.ex.Expand(site.at, name)
	for _, n := range names {
		if certain {
			av.setFlag(n, val)
		} else {
			av.setUnsureFlag(n, val)
		}
	}
	if hasVal || len(next) == 0 {
		return 0
	}
	// The next word is the value of every candidate that takes one. It is
	// removed from the operands only when no candidate can leave it there, so
	// an unclear spelling never hides a word from the operand rules.
	takers := 0
	for _, n := range names {
		if _, ok := st.valueFlags[n]; ok {
			av.flags[n] = next[0]
			takers++
		}
	}
	if takers == len(names) {
		return 1
	}
	return 0
}

// addShort handles clusters such as -rf and attached values such as -d@file.
func (av *parsedArgv) addShort(a string, next []string, st argvStyle) int {
	first := "-" + a[1:2]
	if _, ok := st.valueFlags[first]; ok && len(a) > 2 {
		av.setFlag(first, strings.TrimPrefix(a[2:], "="))
		return 0
	}
	av.flags[a] = ""
	for _, r := range a[1:] {
		if r == '=' {
			break
		}
		av.setFlag("-"+string(r), "")
	}
	last := "-" + a[len(a)-1:]
	if _, ok := st.valueFlags[last]; ok && len(next) > 0 {
		av.flags[last] = next[0]
		return 1
	}
	return 0
}

// flagSite says where an argument sits in its command, so that an
// abbreviated option can be expanded.
type flagSite struct {
	ex *longopts.Session
	at int
}

// operandsAfter returns the positional arguments after the first n words.
func (av *parsedArgv) operandsAfter(n int) []operand {
	if n >= len(av.pos) {
		return nil
	}
	return av.pos[n:]
}
