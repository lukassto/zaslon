package policy

import (
	"path"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
)

// treeRun finds a directory that a command of the line fills with code from
// the network, and a later command of the same line that runs a program from
// it. Two data shapes use the check:
//
//   - a cloner (sources) whose first operand is one of the words, such as
//     `git clone URL [DIR]`: the tree is DIR, or the last part of the URL
//     without ".git";
//   - an unpacker (sinks) in a pipeline after a source, such as
//     `curl URL | tar x -C DIR`: the tree is the value of one of the words, a
//     directory flag, or the working directory.
//
// Like fetchRun it judges the line, not a single command: a clone alone, and a
// run of a program that no command of the line fetched, never match.
func (r *evasionRule) treeRun(u *unit) (string, bool) {
	var trees []string
	for _, cu := range u.children {
		c := cu.cmd
		if dir, ok := r.fetchedTree(u.an, c, cu.env); ok {
			trees = append(trees, dir)
			continue
		}
		if len(trees) == 0 {
			continue
		}
		if run, ok := runsInside(c, trees, cu.env); ok {
			return run, true
		}
	}
	return "", false
}

// fetchedTree returns the directory a cloner or a fed unpacker fills.
func (r *evasionRule) fetchedTree(an *shell.Analysis, c *shell.Command, env *pathEnv) (string, bool) {
	name := lowerBase(c.Name)
	if _, ok := r.movers[name]; ok && len(r.removers) == 0 {
		return r.clonedTree(c, env)
	}
	if _, ok := r.removers[name]; ok && r.fedBySource(an, c) {
		return r.unpackedTree(c, env), true
	}
	return "", false
}

func (r *evasionRule) clonedTree(c *shell.Command, env *pathEnv) (string, bool) {
	pos := parseArgv(c, argvStyle{}).pos
	if len(pos) < 2 || !slices.Contains(r.words, pos[0].val) || pos[1].dynamic {
		return "", false
	}
	if len(pos) >= 3 && !pos[2].dynamic {
		return env.abs(pos[2].val), true
	}
	base := strings.TrimSuffix(path.Base(strings.TrimRight(pos[1].val, "/")), ".git")
	if base == "" || base == "." || base == "/" {
		return "", false
	}
	return env.abs(base), true
}

// fedBySource reports whether an earlier element of the command's pipeline is
// a source.
func (r *evasionRule) fedBySource(an *shell.Analysis, c *shell.Command) bool {
	if c.Pipeline < 0 || c.Pipeline >= len(an.Pipelines) {
		return false
	}
	for _, i := range an.Pipelines[c.Pipeline] {
		prev := &an.Commands[i]
		if prev.Position >= c.Position {
			continue
		}
		if _, ok := r.movers[lowerBase(prev.Name)]; ok {
			return true
		}
	}
	return false
}

func (r *evasionRule) unpackedTree(c *shell.Command, env *pathEnv) string {
	style := argvStyle{valueFlags: map[string]struct{}{}}
	for _, w := range r.words {
		style.valueFlags[w] = struct{}{}
	}
	flags := parseArgv(c, style).flags
	for _, w := range r.words {
		if v, ok := flags[w]; ok && v != "" {
			return env.abs(v)
		}
	}
	return env.abs(".")
}

// runsInside reports a command whose program lies inside one of the trees,
// and returns it. A program named without a slash is found on PATH, not in a
// tree.
func runsInside(c *shell.Command, trees []string, env *pathEnv) (string, bool) {
	if c.Path == "" || !strings.Contains(c.Path, "/") {
		return "", false
	}
	for _, p := range env.absAll(c.Path) {
		for _, t := range trees {
			if p != t && under(p, t) {
				return p, true
			}
		}
	}
	return "", false
}
