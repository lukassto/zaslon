package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/ctxfacts"
	"github.com/lukassto/zaslon/internal/osfs"
	"github.com/lukassto/zaslon/internal/slashpath"
)

// realProbes answers context facts from the machine the hook runs on. The
// environment variables it reads are host facts, see the ctxfacts package.
func realProbes() *ctxfacts.Probes {
	return &ctxfacts.Probes{
		Run:      runProbe,
		Getenv:   os.Getenv,
		ReadFile: func(p string) ([]byte, error) { return os.ReadFile(hostPath(p)) },
		Exists:   func(p string) bool { _, err := os.Lstat(hostPath(p)); return err == nil },
		IsDir:    func(p string) bool { fi, err := os.Stat(hostPath(p)); return err == nil && fi.IsDir() },
		Geteuid:  os.Geteuid,
		ReadFact: readFactFile,
		Now:      time.Now,
	}
}

// readFactFile reads the file of a file fact through osfs, which opens it
// without following a link and reports the open file.
func readFactFile(p string, limit int64) ([]byte, ctxfacts.FileMeta, error) {
	data, info, err := osfs.ReadFactFile(hostPath(p), limit)
	if err != nil {
		return nil, ctxfacts.FileMeta{}, fmt.Errorf("fact file: %w", err)
	}
	return data, ctxfacts.FileMeta{Regular: info.Regular, Size: info.Size, Perm: info.Perm, Owner: info.Owner, ParentDefect: info.ParentDefect}, nil
}

// hostPath turns the slash form the policy works in ("/c/Users/me") into a
// path the host can open. Only Windows needs the change.
func hostPath(p string) string { return nativePath(runtime.GOOS, p) }

// nativePath is [hostPath] for an explicit operating system.
func nativePath(goos, p string) string {
	if goos == "windows" {
		return slashpath.Native(p)
	}
	return p
}

// gitPathOptions are the options whose value is a path.
var gitPathOptions = []string{"--git-dir=", "--work-tree="}

// nativeArgs converts the path arguments of a git probe from the slash form
// to the host form, because git on Windows reads "/c/Users/me" as a path
// outside the repository and refuses the pathspec.
func nativeArgs(goos string, args []string) []string {
	if goos != "windows" {
		return args
	}
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = nativePath(goos, a)
		for _, opt := range gitPathOptions {
			if v, ok := strings.CutPrefix(a, opt); ok {
				out[i] = opt + nativePath(goos, v)
			}
		}
	}
	return out
}

// probeLimit bounds the output read from one git probe.
const probeLimit = 1 << 20

// runProbe runs the git status probe through the hardened git runner, which
// refuses a repository that configures a program git could start. The context
// ends it when the time budget of the call is spent. Only git is probed.
func runProbe(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	if name != "git" {
		return nil, fmt.Errorf("context probe %s: only git is supported", name)
	}
	out, _, err := osfs.Git{Env: os.Environ()}.Run(ctx, hostPath(dir), nativeArgs(runtime.GOOS, args), probeLimit)
	if err != nil {
		return nil, fmt.Errorf("context probe %s: %w", name, err)
	}
	return out, nil
}

// hostGit runs git for the blast radius. The policy hands it directories in
// the slash form, which Windows does not open.
type hostGit struct{ osfs.Git }

// Run converts the directory and the path options, then runs git.
func (g hostGit) Run(ctx context.Context, dir string, args []string, limit int) ([]byte, bool, error) {
	out, truncated, err := g.Git.Run(ctx, hostPath(dir), nativeArgs(runtime.GOOS, args), limit)
	if err != nil {
		return nil, false, fmt.Errorf("git: %w", err)
	}
	return out, truncated, nil
}
