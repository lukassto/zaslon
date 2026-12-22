package app

import (
	"runtime"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/shell"
	"github.com/lukassto/zaslon/internal/slashpath"
)

// treeRequest is what a path_tree measurement needs.
type treeRequest struct {
	targets   []string
	recursive bool
	message   string
	cmd       string
}

// operands returns the non-flag arguments of c that are statically known.
// ok is false when one of them is dynamic, or a glob unless allowGlob is set,
// because the files it names cannot be known without expanding it.
func operands(c shell.Command, valueFlags []string, allowGlob bool) (ops, flags []string, ok bool) {
	skip := false
	endOpts := false
	for i, a := range c.Args {
		switch {
		case skip:
			skip = false
		case endOpts || a == "-" || !strings.HasPrefix(a, "-"):
			if unknownOperand(c, i, allowGlob) {
				return nil, nil, false
			}
			ops = append(ops, a)
		case a == "--":
			endOpts = true
		default:
			flags = append(flags, a)
			skip = slices.Contains(valueFlags, a)
		}
	}
	return ops, flags, true
}

// unknownOperand reports whether the files argument i names cannot be known.
func unknownOperand(c shell.Command, i int, allowGlob bool) bool {
	return slices.Contains(c.DynamicArgs, i) || (!allowGlob && slices.Contains(c.GlobArgs, i))
}

func isRecursive(flags []string, t treeCommand) bool {
	if t.AlwaysTree {
		return true
	}
	for _, f := range flags {
		switch {
		case slices.Contains(t.RecursiveLong, f):
			return true
		case t.RecursiveLetters != "" && !strings.HasPrefix(f, "--") && strings.ContainsAny(f[1:], t.RecursiveLetters):
			return true
		}
	}
	return false
}

// resolveBlastPath makes p absolute: "~" is the home directory, a relative path is
// relative to cwd. It returns "" when that is not possible.
func resolveBlastPath(p, cwd, home string) string {
	out, win := slashpath.Resolve(p, cwd, home)
	if !slashpath.Rooted(out) {
		return ""
	}
	if win && runtime.GOOS == "windows" {
		return slashpath.Native(out)
	}
	return out
}

// treeRequestOf finds the first tabled command of the call and reads its targets.
func (b *Blast) treeRequestOf(call policy.Call, an shell.Analysis) (treeRequest, bool) {
	for _, c := range an.Commands {
		if t, ok := b.tbl.Tree[c.Name]; ok {
			return treeTargets(c, t, call)
		}
	}
	return treeRequest{}, false
}

// treeTargets reads the operands of one tabled command as absolute paths.
func treeTargets(c shell.Command, t treeCommand, call policy.Call) (treeRequest, bool) {
	ops, flags, ok := operands(c, t.ValueFlags, true)
	if !ok || t.SkipOperands > len(ops) {
		return treeRequest{}, false
	}
	ops = ops[t.SkipOperands:]
	if t.DropLast && len(ops) > 0 {
		ops = ops[:len(ops)-1]
	}
	var targets []string
	for _, o := range ops {
		r := resolveBlastPath(o, call.Cwd, call.Home)
		if r == "" {
			return treeRequest{}, false
		}
		targets = append(targets, r)
	}
	if len(targets) == 0 {
		return treeRequest{}, false
	}
	return treeRequest{targets: targets, recursive: isRecursive(flags, t), message: t.Message, cmd: c.Name}, true
}

// writeTarget is the first file the call writes: a path of a file tool, else
// the target of the first write redirection.
func (b *Blast) writeTarget(call policy.Call, an shell.Analysis) string {
	if call.Write && len(call.Paths) > 0 {
		return resolveBlastPath(call.Paths[0], call.Cwd, call.Home)
	}
	for _, c := range an.Commands {
		for _, r := range c.Redirects {
			if !r.Dynamic && !r.IsDescriptor() && slices.Contains(b.tbl.WriteRedirects, r.Op) {
				return resolveBlastPath(r.Target, call.Cwd, call.Home)
			}
		}
	}
	return ""
}

// gitRequest is the repository directory and the words after the global options.
type gitRequest struct {
	dir  string
	verb string
	rest shell.Command
	// repo are the --git-dir and --work-tree options of the command, absolute,
	// handed to git so it measures the repository the command acts on.
	repo []string
}

func (b *Blast) gitRequestOf(call policy.Call, an shell.Analysis) (gitRequest, bool) {
	for _, c := range an.Commands {
		if c.Name == b.tbl.Git.Command {
			return b.gitVerb(c, call)
		}
	}
	return gitRequest{}, false
}

// gitVerb skips the global options of a git command, follows -C (each
// relative to the one before), --git-dir and --work-tree, and returns the
// verb with the words after it.
func (b *Blast) gitVerb(c shell.Command, call policy.Call) (gitRequest, bool) {
	req := gitRequest{dir: call.Cwd, rest: c}
	var gitDir, workTree string
	for i := 0; i < len(c.Args); i++ {
		if !strings.HasPrefix(c.Args[i], "-") {
			req.verb = c.Args[i]
			req.rest.Args = c.Args[i+1:]
			req.rest.DynamicArgs, req.rest.GlobArgs = shiftIndices(c.DynamicArgs, i+1), shiftIndices(c.GlobArgs, i+1)
			break
		}
		name, val, at := b.globalOption(c, i)
		i = at
		if name == "" {
			continue
		}
		if b.movesRepo(name) && slices.Contains(c.DynamicArgs, at) {
			return gitRequest{}, false // the repository cannot be known
		}
		switch name {
		case b.tbl.Git.DirFlag:
			req.dir = resolveBlastPath(val, req.dir, call.Home)
		case b.tbl.Git.GitDirFlag:
			gitDir = resolveBlastPath(val, call.Cwd, call.Home)
		case b.tbl.Git.WorkTreeFlag:
			workTree = resolveBlastPath(val, call.Cwd, call.Home)
		}
	}
	b.pointAt(&req, gitDir, workTree)
	return req, req.verb != "" && req.dir != ""
}

// pointAt aims the request at --work-tree and hands --git-dir and
// --work-tree on to git.
func (b *Blast) pointAt(req *gitRequest, gitDir, workTree string) {
	if workTree != "" {
		req.dir = workTree
	}
	if gitDir == "" {
		return
	}
	req.repo = append(req.repo, b.tbl.Git.GitDirFlag+"="+gitDir)
	if workTree != "" {
		req.repo = append(req.repo, b.tbl.Git.WorkTreeFlag+"="+workTree)
	}
}

// globalOption reads the git global option at c.Args[i] when it takes a
// value, inline or as the next word, and returns the index of its last word.
func (b *Blast) globalOption(c shell.Command, i int) (name, val string, last int) {
	a := c.Args[i]
	if n, v, inline := strings.Cut(a, "="); inline && slices.Contains(b.tbl.Git.ValueFlags, n) {
		return n, v, i
	}
	if slices.Contains(b.tbl.Git.ValueFlags, a) && i+1 < len(c.Args) {
		return a, c.Args[i+1], i + 1
	}
	return "", "", i
}

// movesRepo reports whether a global option changes the repository.
func (b *Blast) movesRepo(name string) bool {
	g := b.tbl.Git
	return name == g.DirFlag || name == g.GitDirFlag || name == g.WorkTreeFlag
}

// shiftIndices moves the indices of a slice that starts at offset to be
// relative to that slice, dropping the ones before it.
func shiftIndices(idx []int, offset int) []int {
	var out []int
	for _, i := range idx {
		if i >= offset {
			out = append(out, i-offset)
		}
	}
	return out
}

// pushTarget is the remote, the source ref and the branch a push would replace.
type pushTarget struct{ remote, src, branch string }

// pushRef reads "remote refspec" from the operands of a git push.
func (b *Blast) pushRef(req gitRequest) (pushTarget, bool) {
	ops, _, ok := operands(req.rest, b.tbl.Git.PushValueFlags, false)
	if !ok || len(ops) < 2 {
		return pushTarget{}, false
	}
	spec := strings.TrimPrefix(ops[1], "+")
	src, dst, found := strings.Cut(spec, ":")
	if !found {
		dst = src
	}
	if src == "" || dst == "" {
		return pushTarget{}, false
	}
	return pushTarget{remote: ops[0], src: src, branch: strings.TrimPrefix(dst, b.tbl.Git.HeadsPrefix)}, true
}
