package policy

import (
	"path"
	"slices"
	"strings"
)

// pathEnv resolves paths of one call against its directories and the file
// system. It is built once per call.
type pathEnv struct {
	home, cwd, project string
	temps              []string
	// scratchVars are the variables that hold a fresh mktemp result at the
	// command this environment belongs to, see scratchNames.
	scratchVars []string
	fs                 FileSystem
	fold               bool
	maxPath            int
	// resolved remembers the real name of a path for the rest of the call, so
	// the scopes of many rules ask the file system once per directory.
	resolved map[string]string
	// dirs are more directories the call may work in besides cwd, after a cd
	// or a directory flag of the command line, see dirFlow. dirsOnly says the
	// unit works in dirs and nowhere else (git -C DIR). dirUnknown says that
	// some directory is not known at all.
	dirs       []string
	dirsOnly   bool
	dirUnknown bool
	// scratchRaw and sessionID are what the host reported for the call. They
	// are read through session(), which derives the session places once.
	scratchRaw, sessionID string
	sess                  *sessionPaths
	sessionDone           bool
}

// workDirs lists the directories the unit may work in: the working directory
// of the call and the directories the command line moved to, or only the
// latter for a command that has its own directory.
func (e *pathEnv) workDirs() []string {
	if e.dirsOnly {
		return e.dirs
	}
	if e.cwd == "" {
		return e.dirs
	}
	return append([]string{e.cwd}, e.dirs...)
}

// abs expands ~ and $HOME and makes the path absolute and clean. A path that
// cannot be made absolute (no cwd) is returned cleaned.
func (e *pathEnv) abs(p string) string { return e.absIn(p, e.cwd) }

// absIn is abs for a path that is relative to dir.
func (e *pathEnv) absIn(p, dir string) string {
	p = foldWindowsPath(e.expandHome(p))
	if !strings.HasPrefix(p, "/") && dir != "" {
		p = dir + "/" + p
	}
	return path.Clean(p)
}

// absAll lists the absolute forms of p, one for each directory the unit may
// work in. A path that does not depend on the directory has one form.
func (e *pathEnv) absAll(p string) []string {
	if len(e.dirs) == 0 {
		return []string{e.abs(p)}
	}
	dirs := e.workDirs()
	if len(dirs) == 0 {
		return []string{e.abs(p)}
	}
	var out []string
	for _, d := range dirs {
		a := e.absIn(p, d)
		if !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}

// expandHome expands a leading ~, $HOME or $PWD (also braced) when the value
// is known, after removing the quotes that the shell leaves around a word it
// could not resolve.
func (e *pathEnv) expandHome(p string) string {
	p = unquote(p)
	for _, v := range []struct{ pre, val string }{
		{"~", e.home}, {"$HOME", e.home}, {"${HOME}", e.home}, {"$PWD", e.cwd}, {"${PWD}", e.cwd},
	} {
		if (p == v.pre || strings.HasPrefix(p, v.pre+"/")) && v.val != "" {
			return v.val + p[len(v.pre):]
		}
	}
	if u, ok := e.userHome(p); ok {
		return u
	}
	return p
}

// userHome expands ~name and ~name/rest to the home directory of another
// user: /root for root, else a sibling of the own home directory (/home/other
// next to /home/u), else below /home. The guess errs towards a real home
// directory, so that rm -rf ~other is judged like rm -rf ~.
func (e *pathEnv) userHome(p string) (string, bool) {
	rest, ok := strings.CutPrefix(p, "~")
	if !ok || rest == "" || rest[0] == '/' {
		return "", false
	}
	name, tail, _ := strings.Cut(rest, "/")
	if strings.Trim(name, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._-") != "" {
		return "", false
	}
	base := "/home"
	if dir := path.Dir(path.Clean(e.home)); e.home != "" && dir != "/" && dir != "." {
		base = dir
	}
	home := base + "/" + name
	if name == "root" {
		home = "/root"
	}
	if tail != "" {
		home += "/" + tail
	}
	return home, true
}

// unquote removes double and single quote characters from a word that the
// shell kept as written.
func unquote(p string) string {
	if !strings.ContainsAny(p, `"'`) {
		return p
	}
	return strings.NewReplacer(`"`, "", "'", "").Replace(p)
}

// variants returns the cleaned absolute path and, when it differs, the path
// with symbolic links resolved. Guard rules check both, like host deny rules.
func (e *pathEnv) variants(p string) []string {
	if p == "" || len(p) > e.maxPath {
		return nil
	}
	var out []string
	for _, a := range e.absAll(p) {
		out = append(out, a)
		if r := e.resolve(a); r != a && r != "" {
			out = append(out, r)
		}
	}
	return out
}

// resolve follows symbolic links of the longest existing prefix and appends
// the rest, so a not yet existing file below a linked directory resolves too.
func (e *pathEnv) resolve(a string) string {
	if r, ok := e.resolved[a]; ok {
		return r
	}
	r := e.resolveUncached(a)
	if e.resolved == nil {
		e.resolved = map[string]string{}
	}
	e.resolved[a] = r
	return r
}

func (e *pathEnv) resolveUncached(a string) string {
	rest := ""
	cur := a
	for range strings.Count(a, "/") + 1 {
		if r, err := e.fs.EvalSymlinks(cur); err == nil {
			return path.Join(r, rest)
		}
		if cur == "/" || cur == "." {
			return a
		}
		rest = path.Join(path.Base(cur), rest)
		cur = path.Dir(cur)
	}
	return a
}
