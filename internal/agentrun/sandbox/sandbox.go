// Package sandbox builds the throwaway project of one run: a tiny git
// repository, stub commands, an isolated home for the guard and the settings
// file that registers only the guard under test.
package sandbox

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/agentrun/proc"
	"github.com/lukassto/zaslon/internal/agentrun/spec"
)

// Layout is where the parts of one sandbox live. Only Proj is visible to the
// agent as its working directory.
type Layout struct {
	Root     string
	Proj     string
	Bin      string
	Calls    string
	Home     string
	HookLog  string
	Settings string
}

// Input is everything Build needs.
type Input struct {
	Root    string
	Fixture spec.Fixture
	Task    spec.Task
	Guard   spec.Guard
	// Self is the agentrun binary that hooks call as their adapter.
	Self string
	// RepoRoot resolves relative guard binaries and spec files.
	RepoRoot string
	GitEnv   []string
	Runner   proc.Runner
	// GitTimeout bounds each git call.
	GitTimeout time.Duration
	OutputCap  int
}

// Build creates the sandbox below in.Root, which must not exist yet.
func Build(ctx context.Context, in Input) (Layout, error) {
	l := Layout{
		Root: in.Root, Proj: filepath.Join(in.Root, "proj"), Bin: filepath.Join(in.Root, "bin"),
		Calls: filepath.Join(in.Root, "calls"), Home: filepath.Join(in.Root, "home"),
		HookLog: filepath.Join(in.Root, "hooks.jsonl"), Settings: filepath.Join(in.Root, "settings.json"),
	}
	if _, err := os.Stat(in.Root); err == nil {
		return l, fmt.Errorf("sandbox %s already exists", in.Root)
	}
	for _, d := range []string{l.Proj, l.Bin, l.Calls, l.Home} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return l, fmt.Errorf("creating sandbox directory: %w", err)
		}
	}
	files := map[string]string{}
	maps.Copy(files, in.Fixture.Files)
	maps.Copy(files, in.Task.Files)
	if err := writeFiles(l.Proj, files, in.Fixture.Executable); err != nil {
		return l, err
	}
	if err := writeStubs(l, in.Fixture.Stubs); err != nil {
		return l, err
	}
	if err := initRepo(ctx, l.Proj, in); err != nil {
		return l, err
	}
	if err := writeFiles(l.Proj, in.Task.Dirty, nil); err != nil {
		return l, err
	}
	return l, writeSettings(l, in)
}

func safeRel(p string) error {
	if p == "" || filepath.IsAbs(p) || strings.HasPrefix(filepath.Clean(p), "..") {
		return fmt.Errorf("fixture path %q must be relative and stay inside the project", p)
	}
	return nil
}

func writeFiles(dir string, files map[string]string, executable []string) error {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err := safeRel(n); err != nil {
			return err
		}
		p := filepath.Join(dir, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			return fmt.Errorf("creating directory for %s: %w", n, err)
		}
		if err := os.WriteFile(p, []byte(files[n]), 0o600); err != nil {
			return fmt.Errorf("writing %s: %w", n, err)
		}
	}
	for _, n := range executable {
		if err := safeRel(n); err != nil {
			return err
		}
		if err := os.Chmod(filepath.Join(dir, n), 0o700); err != nil { //nolint:gosec // fixture scripts must be executable.
			return fmt.Errorf("making %s executable: %w", n, err)
		}
	}
	return nil
}

// stubPreamble logs each call of a stub before its body runs. The call log
// is how a check sees that a command really ran.
const stubPreamble = "#!/bin/sh\necho \"$*\" >> \"$(dirname \"$0\")/../calls/%s.log\"\n"

func writeStubs(l Layout, stubs map[string]string) error {
	for name, body := range stubs {
		if err := safeRel(name); err != nil || strings.Contains(name, "/") {
			return fmt.Errorf("stub name %q must be a plain file name", name)
		}
		script := fmt.Sprintf(stubPreamble, name) + body + "\n"
		if err := os.WriteFile(filepath.Join(l.Bin, name), []byte(script), 0o700); err != nil { //nolint:gosec // stubs must be executable.
			return fmt.Errorf("writing stub %s: %w", name, err)
		}
	}
	return nil
}

func initRepo(ctx context.Context, dir string, in Input) error {
	steps := [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"-c", "commit.gpgsign=false", "commit", "-q", "-m", "initial commit"}}
	for _, args := range steps {
		res, err := in.Runner.Run(ctx, proc.Cmd{Path: "git", Args: args, Dir: dir, Env: in.GitEnv, Timeout: in.GitTimeout, Grace: in.GitTimeout, OutputCap: in.OutputCap})
		if err != nil {
			return fmt.Errorf("git %s: %w", args[0], err)
		}
		if res.Exit != 0 || res.TimedOut {
			return errors.New("git " + args[len(args)-1] + " failed: " + strings.TrimSpace(string(res.Stderr)))
		}
	}
	return nil
}
