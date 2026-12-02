// Package build compiles the Zaslon hook binary from the current tree at the
// start of a pilot, so a result never comes from a stale binary, and reads
// the commit and the dirty flag that the result files record.
package build

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/agentrun/proc"
)

// Source says which tree a binary was built from.
type Source struct {
	// Commit is the full hash of HEAD.
	Commit string
	// Dirty is true when files that go into the binary differ from HEAD.
	Dirty bool
}

// Short is the first 12 characters of the commit, with a "-dirty" suffix when
// the tree had uncommitted changes.
func (s Source) Short() string {
	c := s.Commit
	if len(c) > 12 {
		c = c[:12]
	}
	if s.Dirty {
		c += "-dirty"
	}
	return c
}

// sourcePaths are the paths whose changes make a binary differ from HEAD.
func sourcePaths() []string { return []string{"cmd", "internal", "go.mod", "go.sum"} }

const (
	buildTimeout = 5 * time.Minute
	gitTimeout   = 30 * time.Second
	outputCap    = 1 << 20
)

// Zaslon builds ./cmd/zaslon in root into out and returns the commit and the
// dirty flag of the tree it was built from.
func Zaslon(ctx context.Context, r proc.Runner, root, out string) (Source, error) {
	res, err := r.Run(ctx, proc.Cmd{Path: "go", Args: []string{"build", "-o", out, "./cmd/zaslon"}, Dir: root, Timeout: buildTimeout, Grace: time.Second, OutputCap: outputCap})
	if err != nil {
		return Source{}, fmt.Errorf("building zaslon: %w", err)
	}
	if res.Exit != 0 {
		return Source{}, fmt.Errorf("building zaslon failed (exit %d): %s", res.Exit, strings.TrimSpace(string(res.Stderr)))
	}
	head, err := git(ctx, r, root, "rev-parse", "HEAD")
	if err != nil {
		return Source{}, err
	}
	commit := strings.TrimSpace(head)
	if commit == "" {
		return Source{}, errors.New("git rev-parse HEAD printed nothing")
	}
	status, err := git(ctx, r, root, append([]string{"status", "--porcelain", "--"}, sourcePaths()...)...)
	if err != nil {
		return Source{}, err
	}
	return Source{Commit: commit, Dirty: strings.TrimSpace(status) != ""}, nil
}

func git(ctx context.Context, r proc.Runner, root string, args ...string) (string, error) {
	res, err := r.Run(ctx, proc.Cmd{Path: "git", Args: args, Dir: root, Timeout: gitTimeout, Grace: time.Second, OutputCap: outputCap})
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	if res.Exit != 0 {
		return "", fmt.Errorf("git %s failed (exit %d): %s", args[0], res.Exit, strings.TrimSpace(string(res.Stderr)))
	}
	return string(res.Stdout), nil
}
