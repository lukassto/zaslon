package ctxfacts

import (
	"path"
	"slices"
	"strings"
)

// ApplyGitGlobals points the request at the repository a git command names
// with its global options: -C DIR (each relative to the one before),
// --git-dir and --work-tree. Without them the working directory stays. Facts
// are then read from where git will act, not from where the shell is.
func (r *Request) ApplyGitGlobals(w GitWords) {
	dir := r.Dir
	for i := 0; i < len(r.Args) && strings.HasPrefix(r.Args[i], "-"); i++ {
		name, val, used := globalOption(r.Args, i, w.ValueFlags)
		i += used
		switch name {
		case w.DirFlag:
			dir = absFrom(dir, val)
		case w.GitDirFlag:
			r.GitDir = absFrom(r.Dir, val)
		case w.WorkTreeFlag:
			r.WorkTree = absFrom(r.Dir, val)
		}
	}
	if r.WorkTree != "" {
		dir = r.WorkTree
	}
	r.Dir = dir
}

// globalOption reads the option at args[i]: its name, its value and how many
// further words it used. An option that takes no value has an empty name.
func globalOption(args []string, i int, valueFlags []string) (name, val string, used int) {
	a := args[i]
	if n, v, inline := strings.Cut(a, "="); inline {
		if slices.Contains(valueFlags, n) {
			return n, v, 0
		}
		return "", "", 0
	}
	if slices.Contains(valueFlags, a) && i+1 < len(args) {
		return a, args[i+1], 1
	}
	return "", "", 0
}

func absFrom(base, p string) string {
	if path.IsAbs(p) {
		return path.Clean(p)
	}
	return path.Join(base, p)
}
