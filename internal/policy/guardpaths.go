package policy

import (
	"path"
	"strings"
)

// projectPlaceholder marks a path below the project directory of the call, which a
// guard glob can only express as a path at any depth.
const projectPlaceholder = "{project}/"

// guardGlobs lists the guard path globs that keep one file or directory of the
// person out of the agent's reach: the path itself and every directory above
// it, up to the home directory or the project directory (neither included) or,
// for a path outside both, up to the file system root.
//
// The path itself is a tree when tree is set (a directory whose files all load
// with the authority of the person) and exactly that file otherwise. The
// directories above it match as themselves only: a write to the directory
// (moving it, removing it, replacing it by a link, copying a tree over it,
// changing its mode) swaps what the engine reads, while a write of an unrelated
// file next to it stays allowed.
//
// A path that is not rooted, a glob, and the home directory itself yield
// nothing: the caller either has no root to anchor it to or has written the glob
// it wants.
func guardGlobs(p, home string, tree bool) []string {
	p = anchored(p, home)
	if p == "" {
		return nil
	}
	self := p
	if tree {
		self += "/**"
	}
	out := []string{self}
	for d := path.Dir(p); d != "~" && d != "**" && d != "/" && d != "."; d = path.Dir(d) {
		out = append(out, d)
	}
	return out
}

// anchored writes p as a guard path: "~/rest" below the home directory,
// "**/rest" below the project directory, an absolute path otherwise. It returns
// "" for a path that has no such form.
func anchored(p, home string) string {
	if strings.ContainsAny(p, "*?[") {
		return ""
	}
	if rest, ok := strings.CutPrefix(p, projectPlaceholder); ok {
		if c := path.Clean(rest); c != "." && !strings.HasPrefix(c, "..") {
			return "**/" + c
		}
		return ""
	}
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return "~/" + path.Clean(rest)
	}
	if !strings.HasPrefix(p, "/") {
		return ""
	}
	p = path.Clean(p)
	if p == "/" {
		return "" // the root is no file or directory of the person's
	}
	if h := path.Clean(home); home != "" && h != "/" {
		if p == h {
			return ""
		}
		if rest, ok := strings.CutPrefix(p, h+"/"); ok {
			return "~/" + rest
		}
	}
	return p
}

// guardedPolicyPaths lists the guard globs for every file the engine reads
// with the authority of the person: the user policy file, the user policy
// directories, the policy file of each trusted tree, and the files the caller
// named. An entry of the caller that ends in "/**" stands for a directory and
// everything in it, any other entry for one file; an entry with a pattern in the
// middle is used as written.
func guardedPolicyPaths(opts Options) []string {
	var out []string
	add := func(p string, tree bool) {
		if g := guardGlobs(p, opts.Home, tree); g != nil {
			out = append(out, g...)
		} else if p != "" {
			out = append(out, p)
		}
	}
	for _, p := range opts.ProtectedPaths {
		if dir, ok := strings.CutSuffix(p, "/**"); ok {
			add(dir, true)
			continue
		}
		add(p, false)
	}
	if opts.UserPolicy != "" {
		add(opts.UserPolicy, false)
	}
	for _, d := range opts.Lookup.Dirs {
		add(d, true)
	}
	if opts.Lookup.ProjectRel != "" {
		for _, t := range opts.Lookup.TrustedTrees {
			add(path.Join(t, opts.Lookup.ProjectRel), false)
		}
	}
	return out
}
