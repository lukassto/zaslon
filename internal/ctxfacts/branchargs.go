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
	for _, a := range assigns {
		if strings.HasPrefix(a, "GIT_") {
			return nil, false
		}
	}
	i, ok := skipGlobals(args, s)
	if !ok || i >= len(args) || args[i] != s.Branch.Verb {
		return nil, false
	}
	names, deleting, ok := splitDelete(args[i+1:], s.Branch)
	if !ok || !deleting || len(names) == 0 || len(names) > s.Branch.MaxNames {
		return nil, false
	}
	return names, true
}

// splitDelete separates the options of the delete from its names. It says
// whether a delete option was given, and false for an option or a name that
// is not allowed.
func splitDelete(args []string, w BranchWords) (names []string, deleting, ok bool) {
	rest := false
	for _, a := range args {
		switch {
		case rest || !strings.HasPrefix(a, "-") || a == "-":
			var named bool
			if names, named = addName(names, a, w.NameChars); !named {
				return nil, false, false
			}
		case a == "--":
			rest = true
		default:
			d, allowed := checkOption(a, w)
			if !allowed {
				return nil, false, false
			}
			deleting = deleting || d
		}
	}
	return names, deleting, true
}

// addName adds a plain branch name once, and says false for any other text.
func addName(names []string, n, punct string) ([]string, bool) {
	if !plainName(n, punct) {
		return nil, false
	}
	if slices.Contains(names, n) {
		return names, true
	}
	return append(names, n), true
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
// deletes, and false when the option is not allowed. A short cluster such as
// -df counts letter by letter.
func checkOption(a string, w BranchWords) (deletes, ok bool) {
	if strings.HasPrefix(a, "--") {
		return slices.Contains(w.DeleteFlags, a), slices.Contains(w.Flags, a)
	}
	for _, r := range a[1:] {
		f := "-" + string(r)
		if !slices.Contains(w.Flags, f) {
			return false, false
		}
		deletes = deletes || slices.Contains(w.DeleteFlags, f)
	}
	return deletes, true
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
