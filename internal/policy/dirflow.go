package policy

import (
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
)

// dirFlow follows the directory of a command line from its first command to
// its last, so that scopes and relative paths are judged where a command really
// works. It answers per command: the directory the session started in, plus the
// literal directories earlier commands changed to (a cd may fail, run in a
// subshell or sit behind a condition, so the first one stays a possibility),
// or unknown when a directory is not a literal.
type dirFlow struct {
	cfg  *DirChange
	base *pathEnv
	// dirs are the directories earlier commands changed to, unknown is set when
	// one of them was not a literal.
	dirs    []string
	unknown bool
}

func newDirFlow(cfg *DirChange, base *pathEnv) *dirFlow {
	return &dirFlow{cfg: cfg, base: base}
}

// envFor returns the path context of one command: the base context when the
// line changed no directory, else a copy that carries the directories.
func (f *dirFlow) envFor(c *shell.Command) *pathEnv {
	own, dyn := f.ownDirs(c)
	if len(own) == 0 && !dyn {
		return f.derive(f.dirs, false, f.unknown)
	}
	env := *f.base
	env.dirs, env.dirsOnly = own, true
	env.dirUnknown = f.unknown || dyn
	return &env
}

// wholeLine returns the context for the line as a whole: every directory any
// command moved to counts.
func (f *dirFlow) wholeLine() *pathEnv { return f.derive(f.dirs, false, f.unknown) }

func (f *dirFlow) derive(dirs []string, only, unknown bool) *pathEnv {
	if len(dirs) == 0 && !unknown {
		return f.base
	}
	env := *f.base
	env.dirs, env.dirsOnly, env.dirUnknown = slices.Clone(dirs), only, unknown
	return &env
}

// advance records what the command does to the directory of the commands that
// follow it.
func (f *dirFlow) advance(c *shell.Command) {
	if c.Name == "" {
		// A command that cannot be named may be a cd.
		f.unknown = f.unknown || c.Dynamic
		return
	}
	if !slices.Contains(f.cfg.Commands, c.Name) {
		return
	}
	dest, ok := f.cdTarget(c)
	if !ok {
		f.unknown = true
		return
	}
	for _, d := range f.resolveAll(dest) {
		if !slices.Contains(f.dirs, d) {
			f.dirs = append(f.dirs, d)
		}
	}
}

// cdTarget is the directory a cd, pushd or popd moves to, ok is false when it is
// not a literal: a variable, a glob, "cd -", or popd, which returns to a place
// the analysis does not track.
func (f *dirFlow) cdTarget(c *shell.Command) (string, bool) {
	if c.Name == "popd" || len(c.DynamicArgs) > 0 || len(c.GlobArgs) > 0 || c.Dynamic {
		return "", false
	}
	target := "~"
	for _, a := range c.Args {
		if a == "--" || (strings.HasPrefix(a, "-") && a != "-") {
			continue
		}
		if a == "-" || strings.HasPrefix(a, "+") {
			return "", false
		}
		target = a
	}
	return target, true
}

// ownDirs lists the directories a command works in because of its own words:
// a wrapper (env -C DIR) or a directory flag from the data. dyn is true when
// one of them is not a literal.
func (f *dirFlow) ownDirs(c *shell.Command) (dirs []string, dyn bool) {
	raw := slices.Clone(c.Dirs)
	dyn = c.DirDynamic
	flags := f.cfg.Flags[strings.ToLower(c.Name)]
	for i, a := range c.Args {
		for _, fl := range flags {
			v, ok := flagDir(c.Args, i, a, fl)
			if !ok {
				continue
			}
			if v == "" || argDynamic(c, i, i+1, a == fl) {
				dyn = true
				continue
			}
			raw = append(raw, v)
		}
	}
	for _, r := range raw {
		dirs = append(dirs, f.resolveAll(r)...)
	}
	if len(raw) > 0 && len(dirs) == 0 {
		dyn = true
	}
	return dirs, dyn
}

// flagDir reads the value of the directory flag fl from the word at index i. A
// flag without a value yields "" with ok set.
func flagDir(args []string, i int, a, fl string) (string, bool) {
	switch {
	case a == fl:
		if i+1 < len(args) {
			return args[i+1], true
		}
		return "", true
	case strings.HasPrefix(a, fl+"="):
		return a[len(fl)+1:], true
	case len(fl) == 2 && fl[1] != '-' && strings.HasPrefix(a, fl) && len(a) > 2:
		return a[2:], true
	}
	return "", false
}

// argDynamic reports whether the word at index i, or the word after it when
// the value is a separate word, is not a literal.
func argDynamic(c *shell.Command, i, next int, separate bool) bool {
	if slices.Contains(c.DynamicArgs, i) || slices.Contains(c.GlobArgs, i) {
		return true
	}
	return separate && (slices.Contains(c.DynamicArgs, next) || slices.Contains(c.GlobArgs, next))
}

// resolveAll resolves a literal directory against each directory the command
// line may be in. Nothing resolves when the starting directory is unknown and
// the path is relative.
func (f *dirFlow) resolveAll(dir string) []string {
	var out []string
	if rel := !strings.HasPrefix(f.base.expandHome(unquote(dir)), "/"); !rel {
		return []string{f.base.abs(dir)}
	}
	for _, d := range slices.Concat(f.base.workDirs(), f.dirs) {
		if d == "" {
			continue
		}
		a := f.base.absIn(dir, d)
		if !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}
