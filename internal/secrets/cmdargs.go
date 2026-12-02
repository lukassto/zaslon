package secrets

import "strings"

// cmdArgs is a parsed argument list.
type cmdArgs struct {
	all []string
	// words are the non-flag arguments in order.
	words []string
	// flags are the arguments that start with a dash.
	flags []string
}

func newArgs(args []string) cmdArgs {
	a := cmdArgs{all: args}
	for _, s := range args {
		if strings.HasPrefix(s, "-") && len(s) > 1 {
			a.flags = append(a.flags, s)
		} else {
			a.words = append(a.words, s)
		}
	}
	return a
}

// seq reports whether the words contain the given words in order. A word that
// ends with "*" is a prefix match.
func (a cmdArgs) seq(want []string) bool {
	i := 0
	for _, w := range a.words {
		if i < len(want) && wordEq(w, want[i]) {
			i++
		}
	}
	return i == len(want)
}

func wordEq(w, want string) bool {
	w = strings.ToLower(w)
	if prefix, ok := strings.CutSuffix(want, "*"); ok {
		return strings.HasPrefix(w, prefix)
	}
	return w == want
}

// hasFlag reports whether any flag equals one of names, or is name=value, or
// for single-dash short names is a cluster of short flags that contains it.
func (a cmdArgs) hasFlag(names []string) bool {
	for _, f := range a.flags {
		bare, _, _ := strings.Cut(f, "=")
		for _, n := range names {
			if bare == n {
				return true
			}
			if len(n) == 2 && !strings.HasPrefix(bare, "--") && strings.HasPrefix(bare, "-") && strings.Contains(bare[1:], n[1:]) {
				return true
			}
		}
	}
	return false
}

// hasWord reports whether any word matches one of names.
func (a cmdArgs) hasWord(names []string) bool {
	for _, w := range a.words {
		for _, n := range names {
			if wordEq(w, n) {
				return true
			}
		}
	}
	return false
}

// contains reports whether any argument contains one of the substrings,
// case-insensitively.
func (a cmdArgs) contains(subs []string) bool {
	for _, s := range a.all {
		if containsAny(strings.ToLower(s), subs) {
			return true
		}
	}
	return false
}

// outputFormat returns the value of -o/--output, as in kubectl.
func (a cmdArgs) outputFormat() string {
	for i, s := range a.all {
		switch {
		case s == "-o" || s == "--output":
			if i+1 < len(a.all) {
				return strings.ToLower(a.all[i+1])
			}
		case strings.HasPrefix(s, "--output="):
			return strings.ToLower(s[len("--output="):])
		case strings.HasPrefix(s, "-o="):
			return strings.ToLower(s[3:])
		case strings.HasPrefix(s, "-o") && len(s) > 2 && !strings.HasPrefix(s, "--"):
			return strings.ToLower(s[2:])
		}
	}
	return ""
}

// anyWord reports whether a word satisfies the predicate.
func (a cmdArgs) anyWord(pred func(string) bool) bool {
	for _, w := range a.words {
		if pred(w) {
			return true
		}
	}
	return false
}
