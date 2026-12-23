package ctxfacts

import (
	"bytes"
	"context"
	"slices"
	"strconv"
	"strings"
)

// branchUnmerged answers branch_unmerged for a delete of local branches: how
// many of their commits are on no other local branch and no remote-tracking
// ref. Zero means the delete loses nothing. The answer is unknown unless every
// named branch exists, is checked out in no worktree and was counted.
func (p *Probes) branchUnmerged(ctx context.Context, req Request, s Settings) Value {
	unknown := Value{Text: s.Branch.UnknownMark}
	names, ok := branchNames(req.Args, req.Assigns, s)
	if !ok {
		return unknown
	}
	if _, found := p.findRepo(req.Dir, s.Git); !found && req.GitDir == "" {
		return unknown
	}
	checkedOut, ok := p.checkedOut(ctx, req, s)
	if !ok {
		return unknown
	}
	total := 0
	for _, n := range names {
		if checkedOut[n] {
			return unknown
		}
		c, ok := p.lostCommits(ctx, req, s, n, names)
		if !ok {
			return unknown
		}
		total += c
	}
	return Value{Known: true, Num: total, Text: strconv.Itoa(total)}
}

// run runs git with the request's repository options in front. A result as
// large as the output limit may be cut off and counts as a failure.
func (p *Probes) run(ctx context.Context, req Request, s Settings, args ...string) ([]byte, bool) {
	full := append(p.repoArgs(req, req.Dir), args...)
	out, err := p.Run(ctx, req.Dir, s.Git.Bin, full...)
	if err != nil || len(out) >= s.Branch.MaxOutput {
		return nil, false
	}
	return out, true
}

// checkedOut lists the local branches that a worktree of the repository has
// checked out. A worktree that is listed counts even when its directory is gone.
func (p *Probes) checkedOut(ctx context.Context, req Request, s Settings) (map[string]bool, bool) {
	out, ok := p.run(ctx, req, s, s.Branch.Worktrees...)
	if !ok {
		return nil, false
	}
	set := map[string]bool{}
	prefix := s.Branch.WorktreeBranch + s.Branch.RefPrefix
	for line := range strings.SplitSeq(string(out), "\n") {
		if name, found := strings.CutPrefix(strings.TrimSpace(line), prefix); found {
			set[name] = true
		}
	}
	return set, true
}

// lostCommits counts the commits of branch name that no other ref reaches. The
// branches that the same command deletes do not count as other refs.
func (p *Probes) lostCommits(ctx context.Context, req Request, s Settings, name string, all []string) (int, bool) {
	w := s.Branch
	out, ok := p.run(ctx, req, s, append(append([]string{}, w.Verify...), w.RefPrefix+name)...)
	if !ok {
		return 0, false
	}
	tip, _, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
	if !hexID(tip) {
		return 0, false
	}
	args := append(append([]string{}, w.Count...), tip, w.Not)
	for _, n := range all {
		args = append(args, w.Exclude+n)
	}
	args = append(args, w.Others...)
	out, ok = p.run(ctx, req, s, args...)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(string(bytes.TrimSpace(out)))
	return n, err == nil && n >= 0
}

// hexID reports whether s looks like an object name.
func hexID(s string) bool {
	if len(s) < 40 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

// branchOverwrite answers branch_overwrite for a forced rename or copy: how
// many commits of the target branch are on no other ref once the source and
// the target are left out. A target that does not exist loses nothing. The
// answer is unknown unless the command was fully understood and the target is
// checked out in no worktree.
func (p *Probes) branchOverwrite(ctx context.Context, req Request, s Settings) Value {
	unknown := Value{Text: s.Branch.UnknownMark}
	mv, ok := moveNames(req.Args, req.Assigns, s)
	if !ok {
		return unknown
	}
	if !mv.moving {
		return Value{Known: true, Text: "0"}
	}
	if _, found := p.findRepo(req.Dir, s.Git); !found && req.GitDir == "" {
		return unknown
	}
	n, ok := p.overwritten(ctx, req, s, mv)
	if !ok {
		return unknown
	}
	return Value{Known: true, Num: n, Text: strconv.Itoa(n)}
}

// overwritten counts the commits that the move or copy makes unreachable.
func (p *Probes) overwritten(ctx context.Context, req Request, s Settings, mv moveCmd) (int, bool) {
	source := mv.source
	if source == "" {
		var ok bool
		if source, ok = p.currentBranch(ctx, req, s); !ok {
			return 0, false
		}
	}
	checkedOut, ok := p.checkedOut(ctx, req, s)
	if !ok || checkedOut[mv.target] {
		return 0, false
	}
	exists, ok := p.branchExists(ctx, req, s, mv.target)
	if !ok {
		return 0, false
	}
	if !exists || source == mv.target {
		return 0, true
	}
	return p.lostCommits(ctx, req, s, mv.target, []string{source, mv.target})
}

// currentBranch is the local branch that HEAD names, false when detached.
func (p *Probes) currentBranch(ctx context.Context, req Request, s Settings) (string, bool) {
	out, ok := p.run(ctx, req, s, s.Branch.Head...)
	name, found := strings.CutPrefix(strings.TrimSpace(string(out)), s.Branch.RefPrefix)
	return name, ok && found && plainName(name, s.Branch.NameChars)
}

// branchExists says whether the local branch exists. The ref filter of git
// matches by prefix, so the name is compared in full.
func (p *Probes) branchExists(ctx context.Context, req Request, s Settings, name string) (exists, ok bool) {
	out, ok := p.run(ctx, req, s, append(slices.Clone(s.Branch.Lookup), s.Branch.RefPrefix+name)...)
	if !ok {
		return false, false
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if ref, _, _ := strings.Cut(line, " "); ref == s.Branch.RefPrefix+name {
			return true, true
		}
	}
	return false, true
}
