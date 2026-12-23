package ctxfacts

import (
	"slices"
	"strings"
	"unicode"
)

// branchNames reads the branch names of a delete command from its arguments.
// It says false for anything it cannot judge: a global option that changes
// where git looks, an option outside the delete set, a name that is not plain
// text, no name at all or too many. Nothing here runs a process.
func branchNames(args, assigns []string, s Settings) ([]string, bool) {
	rest, ok := branchArgs(args, assigns, s)
	if !ok {
		return nil, false
	}
	w := s.Branch
	names, deleting, ok := splitOptions(rest, w, w.Flags, w.DeleteFlags)
	if !ok || !deleting || len(names) == 0 || len(names) > w.MaxNames {
		return nil, false
	}
	return slices.Compact(sortedCopy(names)), true
}

// moveCmd is a rename or copy of a branch. Source is empty for the one-name
// form that moves the current branch. Moving is false for a command that moves
// nothing.
type moveCmd struct {
	source, target string
	moving         bool
}

// moveNames reads a rename or copy. It says false for a command it cannot judge.
func moveNames(args, assigns []string, s Settings) (moveCmd, bool) {
	rest, ok := branchArgs(args, assigns, s)
	if !ok {
		return moveCmd{}, false
	}
	w := s.Branch
	if !movesBranch(rest, w) {
		return moveCmd{}, true
	}
	names, marked, ok := splitOptions(rest, w, w.MoveFlags, w.MoveOps)
	if !ok || !marked || len(names) == 0 || len(names) > 2 {
		return moveCmd{}, false
	}
	if len(names) == 1 {
		return moveCmd{target: names[0], moving: true}, true
	}
	return moveCmd{source: names[0], target: names[1], moving: true}, true
}

// movesBranch reports whether the arguments after the verb carry an option
// that moves or copies. The rule that guards a forced rename also fires on the
// global -C of git, so a command without such an option is not its business.
func movesBranch(rest []string, w BranchWords) bool {
	for _, a := range rest {
		switch {
		case a == "--":
			return false
		case strings.HasPrefix(a, "--"):
			if slices.Contains(w.MoveOps, a) {
				return true
			}
		case strings.HasPrefix(a, "-") && len(a) > 1:
			for _, r := range a[1:] {
				if slices.Contains(w.MoveOps, "-"+string(r)) {
					return true
				}
			}
		}
	}
	return false
}

func sortedCopy(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return out
}

// branchArgs checks the command up to the verb and returns what follows it.
func branchArgs(args, assigns []string, s Settings) ([]string, bool) {
	for _, a := range assigns {
		if strings.HasPrefix(a, "GIT_") {
			return nil, false
		}
	}
	i, ok := skipGlobals(args, s)
	if !ok || i >= len(args) || args[i] != s.Branch.Verb {
		return nil, false
	}
	return args[i+1:], true
}

// splitOptions separates the options of the command from its names. Only the
// allowed options may appear. It says whether one of the marks was given, and
// false for an option or a name that is not allowed. The names keep their order
// and their repeats.
func splitOptions(args []string, w BranchWords, allowed, marks []string) (names []string, marked, ok bool) {
	rest := false
	for _, a := range args {
		switch {
		case rest || !strings.HasPrefix(a, "-") || a == "-":
			if !plainName(a, w.NameChars) {
				return nil, false, false
			}
			names = append(names, a)
		case a == "--":
			rest = true
		default:
			d, fine := checkOption(a, allowed, marks)
			if !fine {
				return nil, false, false
			}
			marked = marked || d
		}
	}
	return names, marked, true
}

// skipGlobals returns the index of the git verb. The options that name the
// repository are known, any other option with a value moves git elsewhere.
func skipGlobals(args []string, s Settings) (int, bool) {
	w := s.Git
	i := 0
	for ; i < len(args) && strings.HasPrefix(args[i], "-"); i++ {
		name, _, used := globalOption(args, i, w.ValueFlags)
		if name != "" && !slices.Contains(s.Branch.GlobalFlags, name) {
			return 0, false
		}
		i += used
	}
	return i, true
}

// checkOption judges one option of the command. It says whether the option
// is one of the marks, and false when the option is not allowed. A short cluster such as
// -df counts letter by letter.
func checkOption(a string, allowed, marks []string) (marked, ok bool) {
	if strings.HasPrefix(a, "--") {
		return slices.Contains(marks, a), slices.Contains(allowed, a)
	}
	for _, r := range a[1:] {
		f := "-" + string(r)
		if !slices.Contains(allowed, f) {
			return false, false
		}
		marked = marked || slices.Contains(marks, f)
	}
	return marked, true
}

// plainName accepts letters, digits and the configured punctuation, and not a
// leading dash or a doubled dot, so a name is never an option, a range or a glob.
func plainName(n, punct string) bool {
	if n == "" || strings.HasPrefix(n, "-") || strings.Contains(n, "..") {
		return false
	}
	for _, r := range n {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(punct, r) {
			return false
		}
	}
	return true
}
