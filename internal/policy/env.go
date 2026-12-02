package policy

import (
	"path"
	"strings"
)

// pathEnv resolves paths of one call against its directories and the file
// system. It is built once per call.
type pathEnv struct {
	home, cwd, project string
	temps              []string
	fs                 FileSystem
	fold               bool
	maxPath            int
}

// abs expands ~ and $HOME and makes the path absolute and clean. A path that
// cannot be made absolute (no cwd) is returned cleaned.
func (e *pathEnv) abs(p string) string {
	p = foldWindowsPath(e.expandHome(p))
	if !strings.HasPrefix(p, "/") && e.cwd != "" {
		p = e.cwd + "/" + p
	}
	return path.Clean(p)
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
	a := e.abs(p)
	r := e.resolve(a)
	if r == a || r == "" {
		return []string{a}
	}
	return []string{a, r}
}

// resolve follows symbolic links of the longest existing prefix and appends
// the rest, so a not yet existing file below a linked directory resolves too.
func (e *pathEnv) resolve(a string) string {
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
