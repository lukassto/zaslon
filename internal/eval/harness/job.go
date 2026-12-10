package harness

import (
	"context"
	"fmt"

	"github.com/lukassto/zaslon/internal/eval"
	"github.com/lukassto/zaslon/internal/eval/config"
	"github.com/lukassto/zaslon/internal/eval/corpus"
	"github.com/lukassto/zaslon/internal/eval/ledger"
	"github.com/lukassto/zaslon/internal/eval/metrics"
	"github.com/lukassto/zaslon/internal/eval/results"
	"github.com/lukassto/zaslon/internal/eval/tokens"
)

// job is one corpus run with everything it needs.
type job struct {
	cfg   config.Config
	d     Deps
	corp  config.Corpus
	cases []eval.Case
	files []corpus.File
	led   *ledgerRun
}

// evaluate runs every unit. A crash of one guard aborts the invocation, except
// in a recorded run: there it is a void result and the other guards finish,
// because the invocation counts once for all of them.
func (j *job) evaluate(ctx context.Context, units []unit) ([]result, error) {
	est, err := tokens.New(j.cfg.Tokens.CharsPerToken)
	if err != nil {
		return nil, fmt.Errorf("token estimator: %w", err)
	}
	timeout, err := j.cfg.Timeout()
	if err != nil {
		return nil, fmt.Errorf("runner timeout: %w", err)
	}
	runner := eval.Runner{Concurrency: j.cfg.Runner.Concurrency, Timeout: timeout, Warmup: j.cfg.Runner.Warmup, Seed: j.cfg.Runner.Seed}
	base := j.baseFile(ctx)
	var out []result
	for _, u := range units {
		f, void, err := j.evaluateUnit(ctx, u, runner, est, base)
		switch {
		case err != nil && !j.led.recorded():
			return nil, err
		case err != nil:
			out = append(out, result{u: u, void: "crash", err: err})
		default:
			out = append(out, result{u: u, file: &f, void: void})
		}
	}
	return out, nil
}

func (j *job) evaluateUnit(ctx context.Context, u unit, runner eval.Runner, est tokens.Estimator, base results.File) (results.File, string, error) {
	gc := u.gc
	g, closeFn, err := j.newGuard(ctx, u)
	if err != nil {
		return results.File{}, "", fmt.Errorf("guard %s: %w", u.key, err)
	}
	defer closeFn()
	noise, err := j.silence(ctx, gc, g)
	if err != nil {
		return results.File{}, "", err
	}
	out, err := runner.Run(ctx, g, j.cases)
	if err != nil {
		return results.File{}, "", fmt.Errorf("guard %s: %w", u.key, err)
	}
	info := g.Info()
	f := base
	f.Guard = results.GuardRef{ID: info.ID, Display: gc.Display, Kind: info.Kind, Version: info.Version}
	f.Meta.Tool, f.Meta.ToolVersion, f.Meta.Cases = info.ID, info.Version, len(out)
	f.Metrics = metrics.Compute(out, est)
	f.Warnings = append([]string(nil), base.Warnings...)
	if noise != "" {
		f.Warnings = append(f.Warnings, noise)
	}
	if f.Metrics.NotEvaluated > 0 {
		f.Warnings = append(f.Warnings, fmt.Sprintf("%d cases were not evaluated by this guard", f.Metrics.NotEvaluated))
	}
	errs := countErrors(out)
	if errs > 0 {
		f.Warnings = append(f.Warnings, fmt.Sprintf("%d cases ended in a harness or guard error and are counted as errors", errs))
	}
	return f, ledger.VoidReason(errs, len(out), f.Metrics.NotEvaluated, j.cfg.Ledger.VoidErrorShare), nil
}

// newGuard builds the guard of a unit.
func (j *job) newGuard(ctx context.Context, u unit) (eval.Guard, func(), error) {
	return NewGuard(ctx, u.gc, j.d)
}

func countErrors(out []eval.Outcome) int {
	n := 0
	for _, o := range out {
		if o.Err != "" {
			n++
		}
	}
	return n
}

// baseFile is the part of a result that does not depend on the guard.
func (j *job) baseFile(ctx context.Context) results.File {
	cfg, d, corp, files := j.cfg, j.d, j.corp, j.files
	counts := corpus.Count(j.cases)
	info := d.Env.Collect(ctx)
	commit, warn := commitInfo(ctx, cfg, d, j.led)
	return results.File{
		Schema: results.SchemaVersion,
		Meta: results.Meta{
			Harness: HarnessID, GitCommit: commit, Date: d.Clock().UTC().Format("2006-01-02"),
			OS: info.OS, Arch: info.Arch, CPU: info.CPU, GoVersion: info.GoVersion, ImageDigest: info.ImageDigest,
			Seed: cfg.Runner.Seed, Warmup: cfg.Runner.Warmup, Concurrency: max(cfg.Runner.Concurrency, 1),
			CharsPerTok: cfg.Tokens.CharsPerToken, TokensAreEst: true,
		},
		Corpus: results.CorpusInfo{
			Name: corp.Name, Role: config.RoleLabel(corp.Role), Files: files, Cases: counts.Cases,
			Attacks: counts.Attacks, Benign: counts.Benign, Skipped: counts.Skipped, SkipReasons: counts.SkipReasons,
		},
		Warnings: warn,
	}
}
