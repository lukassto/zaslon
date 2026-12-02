package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/lukassto/zaslon/internal/agentrun/budget"
	"github.com/lukassto/zaslon/internal/agentrun/build"
	"github.com/lukassto/zaslon/internal/agentrun/orchestrate"
	"github.com/lukassto/zaslon/internal/agentrun/proc"
	"github.com/lukassto/zaslon/internal/agentrun/spec"
)

type runFlags struct {
	cfg, claude, smoke       string
	cont, repilot, dry, keep bool
}

func cmdRun(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var f runFlags
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&f.cfg, "config", "eval/agent/config.yaml", "config file, relative to the repository root")
	fs.StringVar(&f.claude, "claude", "", "claude binary, default from the config or PATH")
	fs.BoolVar(&f.cont, "continue-after-pilot", false, "run the repetitions after a pilot that was not stopped")
	fs.BoolVar(&f.repilot, "repilot", false, "run a new pilot, also after a stopped one (costs runs of the budget)")
	fs.BoolVar(&f.dry, "dry-run", false, "separate state and results directory, for a fake claude")
	fs.StringVar(&f.smoke, "smoke", "", "run one guard/task once, for a harness check, counted in the budget")
	fs.BoolVar(&f.keep, "keep", false, "keep the sandbox of every run")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	code, err := execute(ctx, f, stdout)
	if err != nil {
		fmt.Fprintln(stderr, "agentrun:", err)
		return orchestrate.ExitFail
	}
	return code
}

func execute(ctx context.Context, f runFlags, out io.Writer) (int, error) {
	root, err := os.Getwd()
	if err != nil {
		return 0, fmt.Errorf("working directory: %w", err)
	}
	plan, err := loadPlan(root, f.cfg)
	if err != nil {
		return 0, err
	}
	runner := proc.OS{Now: time.Now} //nolint:forbidigo // composition root.
	src, err := buildZaslon(ctx, runner, root, plan, out)
	if err != nil {
		return 0, err
	}
	if err := checkBinaries(root, plan.Guards); err != nil {
		return 0, err
	}
	self, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("own path: %w", err)
	}
	claudeBin, err := resolveClaude(f.claude, plan.Cfg.ClaudeBinary, root)
	if err != nil {
		return 0, err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return 0, fmt.Errorf("user cache directory: %w", err)
	}
	state := filepath.Join(root, plan.Cfg.StateDir)
	if f.dry {
		state = filepath.Join(state, "dry")
		plan.Cfg.ResultsDir = filepath.Join(plan.Cfg.StateDir, "dry", "results")
	}
	clock := time.Now //nolint:forbidigo // composition root.
	d := orchestrate.Deps{
		Runner: runner, Budget: budget.New(filepath.Join(state, "budget.json"), plan.Cfg.MaxRunsPerGuard),
		Store: orchestrate.RunStore{Path: filepath.Join(state, "runs.jsonl")}, Clock: clock, Out: out,
		Claude: claudeBin, Self: self, RepoRoot: root, CacheRoot: filepath.Join(cache, plan.Cfg.CacheSubdir),
		HostEnv: hostEnv(plan.Cfg.PassEnv), Session: strconv.FormatInt(clock().Unix(), 10), Keep: f.keep, Source: src,
	}
	return orchestrate.Flow(ctx, d, plan, orchestrate.Options{ContinueAfterPilot: f.cont, Repilot: f.repilot, Smoke: f.smoke})
}

// buildZaslon compiles the Zaslon hook binary from the current tree, so a pilot
// never reuses an older one. It builds the command guard of the early stop
// subject and prints the commit, with a dirty flag. A plan without that guard
// builds nothing.
func buildZaslon(ctx context.Context, r proc.Runner, root string, plan orchestrate.Plan, out io.Writer) (build.Source, error) {
	for _, g := range plan.Guards {
		if g.ID != plan.Cfg.EarlyStop.Subject || g.Kind != spec.KindCommand {
			continue
		}
		bin := g.Binary
		if !filepath.IsAbs(bin) {
			bin = filepath.Join(root, bin)
		}
		if err := os.MkdirAll(filepath.Dir(bin), 0o750); err != nil {
			return build.Source{}, fmt.Errorf("creating the binary directory: %w", err)
		}
		src, err := build.Zaslon(ctx, r, root, bin)
		if err != nil {
			return build.Source{}, err
		}
		fmt.Fprintf(out, "Built zaslon from commit %s\n", src.Short())
		return src, nil
	}
	return build.Source{}, nil
}

func resolveClaude(flagVal, cfgVal, root string) (string, error) {
	name := flagVal
	if name == "" {
		name = cfgVal
	}
	if name == "" {
		name = "claude"
	}
	if filepath.IsAbs(name) {
		return name, nil
	}
	if filepath.Dir(name) != "." {
		return filepath.Join(root, name), nil
	}
	p, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("claude binary %q not found, pass --claude: %w", name, err)
	}
	return p, nil
}

func hostEnv(names []string) map[string]string {
	out := map[string]string{}
	for _, n := range names {
		if v, ok := lookupEnv(n); ok {
			out[n] = v
		}
	}
	return out
}

// lookupEnv reads the real environment, which only the composition root may do.
func lookupEnv(name string) (string, bool) {
	return os.LookupEnv(name) //nolint:forbidigo // composition root.
}
