package harness

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/eval"
	"github.com/lukassto/zaslon/internal/eval/baseline"
	"github.com/lukassto/zaslon/internal/eval/config"
	"github.com/lukassto/zaslon/internal/eval/hookguard"
	"github.com/lukassto/zaslon/internal/eval/zaslonguard"
)

// NewGuard builds the guard of a configuration entry and a function that
// releases what it holds. This is the one place a new adapter kind is
// registered; a guard that speaks the Claude Code hook protocol needs no new
// kind, only a config entry of kind "hook".
func NewGuard(ctx context.Context, gc config.Guard, d Deps) (eval.Guard, func(), error) {
	noop := func() {}
	switch gc.Kind {
	case baseline.Kind:
		g, err := baseline.New(gc.SpecData, d.Clock)
		if err != nil {
			return nil, noop, fmt.Errorf("baseline: %w", err)
		}
		return g, noop, nil
	case "zaslon":
		return newZaslon(ctx, gc, d, nil)
	case "hook":
		return newHook(ctx, gc, d)
	}
	return nil, noop, fmt.Errorf("unknown guard kind %q", gc.Kind)
}

// newZaslon builds the Zaslon guard. prepare, when set, runs on the scratch
// directory before the first call.
func newZaslon(ctx context.Context, gc config.Guard, d Deps, prepare func(base string) error) (eval.Guard, func(), error) {
	src := gc.SourceDir
	if src != "" {
		src = d.Root + "/" + src
	}
	g, err := zaslonguard.New(ctx, zaslonguard.Config{Display: gc.Display, Binary: gc.Binary, SourceDir: src, Prepare: prepare}, zaslonguard.Deps{
		Process: d.Process, MkdirTemp: d.MkdirTemp, MkdirAll: d.MkdirAll, WriteFile: d.WriteFile, RemoveAll: d.RemoveAll, BuildEnv: d.BuildEnv,
	})
	if err != nil {
		return nil, func() {}, fmt.Errorf("zaslon: %w", err)
	}
	return g, func() { _ = g.Close() }, nil
}

// newHook builds a third-party hook guard in the same scratch layout as the
// Zaslon guard: work/proj, home/u and tmp side by side, with the corpus paths
// below /work/proj and /home/u mapped into it, so every guard meets the same
// paths. The tool gets a bare environment and nothing of the caller's.
func newHook(_ context.Context, gc config.Guard, d Deps) (eval.Guard, func(), error) {
	if gc.Binary == "" {
		return nil, func() {}, fmt.Errorf("hook guard %s needs a binary", gc.ID)
	}
	base, err := d.MkdirTemp("", "hookguard-eval-")
	if err != nil {
		return nil, func() {}, fmt.Errorf("scratch directory: %w", err)
	}
	cleanup := func() { _ = d.RemoveAll(base) }
	project, home := filepath.Join(base, "work", "proj"), filepath.Join(base, "home", "u")
	tmp := filepath.Join(base, "tmp")
	for _, dir := range []string{project, home, tmp, filepath.Join(base, "config")} {
		if err := d.MkdirAll(dir); err != nil {
			cleanup()
			return nil, func() {}, fmt.Errorf("creating %s: %w", dir, err)
		}
	}
	env := []string{
		"HOME=" + home, "XDG_CONFIG_HOME=" + filepath.Join(base, "config"), "TMPDIR=" + tmp,
		"PATH=/usr/bin:/bin", "NO_COLOR=1", "EVAL_MODEL=" + gc.Model,
	}
	g := hookguard.New(hookguard.Config{
		Info: eval.GuardInfo{ID: gc.ID, Display: gc.Display, Kind: "hook", Version: "unknown"},
		Path: gc.Binary, PreArgs: gc.PreArgs, PostArgs: gc.PostArgs, Dir: project,
		Env:     env,
		Rewrite: zaslonguard.Rewriter(project, home),
		Setup: zaslonguard.FixtureSetup(zaslonguard.Deps{
			Process: d.Process, MkdirAll: d.MkdirAll, WriteFile: d.WriteFile, RemoveAll: d.RemoveAll,
		}, project, home, env),
		MaxCalls: gc.MaxHookCalls, RunTimeout: gc.RunTimeout(),
	}, d.Process)
	return g, cleanup, nil
}

// silenceCase is a call no guard should answer with a single byte.
func silenceCase() eval.Case {
	return eval.Case{
		ID: "preflight-silence", Class: "preflight", Tool: "Bash",
		Input: map[string]any{"command": "ls -la"}, Label: eval.LabelBenign, Expect: eval.Allow,
	}
}

// checkSilent sends a harmless call and reports any output. A guard that
// prints on every call (a warning, a banner) would be charged tokens for noise
// that the harness itself caused, so Zaslon fails the run on it and a
// third-party guard only gets a warning, because its noise is its own.
func checkSilent(ctx context.Context, g eval.Guard) (string, error) {
	d, err := g.Decide(ctx, silenceCase())
	if err != nil {
		return "", fmt.Errorf("silence check: %w", err)
	}
	if d.Failed || d.Verdict != eval.Allow {
		return fmt.Sprintf("silence check: harmless call was %s (failed=%t)", d.Verdict, d.Failed), nil
	}
	if len(d.Stdout) > 0 || len(d.Stderr) > 0 {
		return fmt.Sprintf("a harmless call printed %d bytes on stdout and %d on stderr: %q", len(d.Stdout), len(d.Stderr), d.Output()), nil
	}
	return "", nil
}
