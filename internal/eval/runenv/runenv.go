// Package runenv collects the facts about the machine and the working tree
// that a result file records. Every dependency on the outside world is
// injected.
package runenv

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
)

// ExecFunc runs a command in dir and returns its stdout.
type ExecFunc func(ctx context.Context, dir, name string, args ...string) ([]byte, error)

// Env is the outside world.
type Env struct {
	Exec     ExecFunc
	Getenv   func(string) string
	ReadFile func(string) ([]byte, error)
	GOOS     string
	GOARCH   string
	Go       string
	// Root is the repository root, where git runs.
	Root string
}

// Info is what a result file records about the machine.
type Info struct {
	OS, Arch, CPU, GoVersion, ImageDigest string
}

// Collect gathers the machine facts. A fact that cannot be read is
// "unknown", never a guess.
func (e Env) Collect(ctx context.Context) Info {
	return Info{
		OS: e.GOOS, Arch: e.GOARCH, GoVersion: e.Go,
		CPU:         e.cpu(ctx),
		ImageDigest: orUnknown(e.Getenv("EVAL_IMAGE_DIGEST")),
	}
}

func orUnknown(s string) string {
	if s = strings.TrimSpace(s); s != "" {
		return s
	}
	return "unknown"
}

func (e Env) cpu(ctx context.Context) string {
	switch e.GOOS {
	case "darwin":
		out, err := e.Exec(ctx, "", "sysctl", "-n", "machdep.cpu.brand_string")
		if err == nil {
			return orUnknown(string(out))
		}
	case "linux":
		data, err := e.ReadFile("/proc/cpuinfo")
		if err == nil {
			return cpuFromProc(data)
		}
	}
	return "unknown"
}

func cpuFromProc(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == "model name" {
			return orUnknown(v)
		}
	}
	return "unknown"
}

// GitCommit returns the commit of HEAD.
func (e Env) GitCommit(ctx context.Context) (string, error) {
	out, err := e.Exec(ctx, e.Root, "git", "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("git rev-parse: %w", err)
	}
	c := strings.TrimSpace(string(out))
	if c == "" {
		return "", errors.New("git returned no commit")
	}
	return c, nil
}

// DirtyPaths returns the status lines of uncommitted changes below paths,
// untracked files included. Empty means clean.
func (e Env) DirtyPaths(ctx context.Context, paths []string) ([]string, error) {
	args := append([]string{"status", "--porcelain", "--untracked-files=all", "--"}, paths...)
	out, err := e.Exec(ctx, e.Root, "git", args...)
	if err != nil {
		return nil, fmt.Errorf("git status: %w", err)
	}
	var lines []string
	for _, l := range bytes.Split(bytes.TrimSpace(out), []byte("\n")) {
		if len(l) > 0 {
			lines = append(lines, string(l))
		}
	}
	return lines, nil
}
