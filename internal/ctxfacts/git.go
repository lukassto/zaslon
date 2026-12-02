package ctxfacts

import (
	"bytes"
	"context"
	"path"
	"strconv"
	"strings"
)

// repo is a git repository found above a directory.
type repo struct{ gitDir, commonDir string }

// findRepo walks up from start to the first directory with a git marker. A
// marker file (a linked worktree) is followed to its git dir. It reads files
// only and starts no process.
func (p *Probes) findRepo(start string, w GitWords) (repo, bool) {
	for d := path.Clean(start); ; d = path.Dir(d) {
		marker := path.Join(d, w.Dir)
		switch {
		case p.IsDir(marker):
			return p.withCommon(repo{gitDir: marker}, w), true
		case p.Exists(marker):
			if g, ok := p.followFile(d, marker, w); ok {
				return p.withCommon(repo{gitDir: g}, w), true
			}
			return repo{}, false
		}
		if d == "/" || d == "." {
			return repo{}, false
		}
	}
}

func (p *Probes) followFile(dir, marker string, w GitWords) (string, bool) {
	b, err := p.ReadFile(marker)
	if err != nil {
		return "", false
	}
	target, ok := strings.CutPrefix(strings.TrimSpace(string(b)), w.GitDirPrefix)
	if !ok || target == "" {
		return "", false
	}
	if !path.IsAbs(target) {
		target = path.Join(dir, target)
	}
	return target, true
}

func (p *Probes) withCommon(r repo, w GitWords) repo {
	r.commonDir = r.gitDir
	if b, err := p.ReadFile(path.Join(r.gitDir, w.CommonDir)); err == nil {
		c := strings.TrimSpace(string(b))
		if !path.IsAbs(c) {
			c = path.Join(r.gitDir, c)
		}
		r.commonDir = c
	}
	return r
}

// repoOf is the repository the request names with --git-dir, else the one
// found above its directory.
func (p *Probes) repoOf(req Request, w GitWords) (repo, bool) {
	if req.GitDir != "" {
		return p.withCommon(repo{gitDir: req.GitDir}, w), true
	}
	return p.findRepo(req.Dir, w)
}

// branch answers branch_protected from the files of the repository. A
// directory outside any repository is known and not protected.
func (p *Probes) branch(req Request, s Settings) Value {
	r, ok := p.repoOf(req, s.Git)
	if !ok {
		return Value{Known: true}
	}
	b, err := p.ReadFile(path.Join(r.gitDir, s.Git.Head))
	if err != nil {
		return Value{}
	}
	name, onBranch := strings.CutPrefix(strings.TrimSpace(string(b)), s.Git.HeadPrefix)
	if !onBranch {
		return Value{Known: true}
	}
	prot := globAny(s.ProtectedBranches, name) || name == p.defaultBranch(r, s.Git)
	return Value{Known: true, Bool: prot, Text: name}
}

// defaultBranch is the branch the remote calls its default, or "" when the
// clone has no record of it.
func (p *Probes) defaultBranch(r repo, w GitWords) string {
	b, err := p.ReadFile(path.Join(r.commonDir, w.OriginHead))
	if err != nil {
		return ""
	}
	ref, ok := strings.CutPrefix(strings.TrimSpace(string(b)), w.OriginPrefix)
	if !ok {
		return ""
	}
	_, name, _ := strings.Cut(ref, "/")
	return name
}

// dirty counts the changed and untracked files below the request paths with
// git status. A target outside any repository counts zero, a failed status
// makes the whole answer unknown.
func (p *Probes) dirty(ctx context.Context, req Request, s Settings) Value {
	targets := req.Paths
	if len(targets) == 0 {
		targets = []string{req.Dir}
	}
	if s.MaxPaths > 0 && len(targets) > s.MaxPaths {
		targets = targets[:s.MaxPaths]
	}
	total := 0
	for _, t := range targets {
		n, ok := p.statusCount(ctx, req, t, s)
		if !ok {
			return Value{}
		}
		total += n
		if total >= s.DirtyCap {
			return countValue(s.DirtyCap, s)
		}
	}
	return countValue(total, s)
}

func countValue(n int, s Settings) Value {
	text := strconv.Itoa(n)
	if n >= s.DirtyCap {
		text += s.CapMark
	}
	return Value{Known: true, Num: n, Text: text}
}

func (p *Probes) statusCount(ctx context.Context, req Request, target string, s Settings) (int, bool) {
	start := target
	if !p.IsDir(start) {
		start = path.Dir(target)
	}
	if req.GitDir == "" {
		if _, ok := p.findRepo(start, s.Git); !ok {
			return 0, true
		}
	}
	args := append(p.repoArgs(req, start), s.Git.Status...)
	args = append(args, "--", target)
	out, err := p.Run(ctx, start, s.Git.Bin, args...)
	if err != nil {
		return 0, false
	}
	out = bytes.TrimSpace(out)
	if len(out) == 0 {
		return 0, true
	}
	return bytes.Count(out, []byte("\n")) + 1, true
}

// repoArgs are the global options that aim git at the named repository.
func (p *Probes) repoArgs(req Request, start string) []string {
	if req.GitDir == "" {
		return nil
	}
	work := req.WorkTree
	if work == "" {
		work = start
	}
	return []string{"--git-dir=" + req.GitDir, "--work-tree=" + work}
}
