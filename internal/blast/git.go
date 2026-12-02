package blast

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// refRe is the alphabet of a reference name that is handed to git. A name
// from the agent's command never starts with a dash, so it cannot be an option.
var refRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._/@^~+-]*$`)

// safeGitFlags keep a measurement from running anything a repository can
// configure to run: no file system monitor hook, no optional index lock.
func safeGitFlags() []string {
	return []string{"--no-optional-locks", "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false"}
}

// DirtyResult counts the working tree changes git reports.
type DirtyResult struct {
	Modified  int
	Untracked int
	AtLeast   bool
}

// Dirty counts the modified and untracked files of the repository at dir
// from `git status --porcelain`.
// repo are global options that aim git at a repository, such as --git-dir=X.
func (m Measurer) Dirty(ctx context.Context, dir string, repo ...string) (DirtyResult, error) {
	args := append(append(slices.Clone(repo), safeGitFlags()...), "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames", "--ignore-submodules=all")
	out, truncated, err := m.Git.Run(ctx, dir, args, m.Limits.MaxGitBytes)
	if err != nil {
		return DirtyResult{}, fmt.Errorf("blast: git status: %w", err)
	}
	res := DirtyResult{AtLeast: truncated}
	records := 0
	for rec := range bytes.SplitSeq(out, []byte{0}) {
		if len(rec) < 3 {
			continue
		}
		records++
		if records > m.Limits.MaxEntries {
			res.AtLeast = true
			break
		}
		if rec[0] == '?' && rec[1] == '?' {
			res.Untracked++
		} else if rec[0] != '!' {
			res.Modified++
		}
	}
	return res, nil
}

// RewriteResult counts the commits a force push would drop from the remote.
type RewriteResult struct {
	Commits int
	AtLeast bool
}

// Rewrite counts the commits that remote/branch has and src does not, which
// a forced update of the branch from src would remove. All names are checked
// against refRe first.
func (m Measurer) Rewrite(ctx context.Context, dir, src, remote, branch string, repo ...string) (RewriteResult, error) {
	for _, name := range []string{src, remote, branch} {
		if !refRe.MatchString(name) || strings.Contains(name, "..") {
			return RewriteResult{}, ErrBadRef
		}
	}
	rng := src + "..refs/remotes/" + remote + "/" + branch
	args := append(append(slices.Clone(repo), safeGitFlags()...), "rev-list", "--count", "--max-count="+strconv.Itoa(m.Limits.GitCap), rng)
	out, _, err := m.Git.Run(ctx, dir, args, m.Limits.MaxGitBytes)
	if err != nil {
		return RewriteResult{}, fmt.Errorf("blast: git rev-list: %w", err)
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || n < 0 {
		return RewriteResult{}, errors.New("blast: git rev-list: unexpected output")
	}
	return RewriteResult{Commits: n, AtLeast: n >= m.Limits.GitCap}, nil
}
