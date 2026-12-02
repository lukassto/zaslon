package main

import (
	"context"
	"fmt"
	"os"
	"runtime"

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
	}
}

// hostPath turns the slash form the policy works in ("/c/Users/me") into a
// path the host can open. Only Windows needs the change.
func hostPath(p string) string {
	if runtime.GOOS == "windows" {
		return slashpath.Native(p)
	}
	return p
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
	out, _, err := osfs.Git{Env: os.Environ()}.Run(ctx, hostPath(dir), args, probeLimit)
	if err != nil {
		return nil, fmt.Errorf("context probe %s: %w", name, err)
	}
	return out, nil
}
