// Package harness runs the evaluation: it loads a corpus, applies the
// held-out gate, runs every configured guard, computes the metrics, writes
// one result file per guard and prints the report. It is the only package
// that knows all the others, and it takes the outside world as Deps.
package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/eval"
	"github.com/lukassto/zaslon/internal/eval/config"
	"github.com/lukassto/zaslon/internal/eval/corpus"
	"github.com/lukassto/zaslon/internal/eval/gate"
	"github.com/lukassto/zaslon/internal/eval/hookguard"
	"github.com/lukassto/zaslon/internal/eval/metrics"
	"github.com/lukassto/zaslon/internal/eval/report"
	"github.com/lukassto/zaslon/internal/eval/results"
	"github.com/lukassto/zaslon/internal/eval/runenv"
	"github.com/lukassto/zaslon/internal/eval/tokens"
)

// HarnessID names the harness and its result layout in every result file.
const HarnessID = "zaslon-eval/1"

// Deps is the outside world of a run.
type Deps struct {
	Env       runenv.Env
	Root      string
	ReadFile  func(string) ([]byte, error)
	WriteFile func(path string, data []byte) error
	Exists    func(string) bool
	MkdirAll  func(string) error
	MkdirTemp func(dir, pattern string) (string, error)
	RemoveAll func(string) error
	Clock     func() time.Time
	Process   hookguard.Process
	BuildEnv  []string
	Out       io.Writer
}

// Request is one invocation.
type Request struct {
	Corpus string
	// Guards limits the run to these guard ids. Empty means all.
	Guards []string
	// Rerun allows a repeat of a held-out evaluation at the same commit.
	Rerun bool
}

// Run evaluates the requested corpus and returns the result files it wrote.
func Run(ctx context.Context, cfg config.Config, d Deps, req Request) ([]results.File, error) {
	cfg, err := config.Resolve(cfg, d.Root, d.ReadFile)
	if err != nil {
		return nil, fmt.Errorf("resolving guards: %w", err)
	}
	corp, err := find(cfg, req.Corpus)
	if err != nil {
		return nil, err
	}
	cases, files, err := corpus.LoadAll(d.ReadFile, sources(d.Root, corp))
	if err != nil {
		return nil, fmt.Errorf("loading corpus %s: %w", corp.Name, err)
	}
	var ticket *gate.Ticket
	g := newGate(cfg, d)
	if corp.Role == "held-out" {
		t, err := g.Admit(ctx, digestOf(files), req.Rerun)
		if err != nil {
			return nil, fmt.Errorf("held-out gate: %w", err)
		}
		ticket = &t
	}
	out, err := (&job{cfg: cfg, d: d, req: req, corp: corp, cases: cases, files: files, ticket: ticket}).evaluate(ctx)
	if err != nil {
		return nil, err
	}
	if ticket != nil {
		if err := g.Record(digestOf(files), ticket.Commit); err != nil {
			return nil, fmt.Errorf("recording the held-out run: %w", err)
		}
	}
	if err := report.Render(d.Out, out); err != nil {
		return nil, fmt.Errorf("rendering report: %w", err)
	}
	return out, nil
}

func find(cfg config.Config, name string) (config.Corpus, error) {
	for _, c := range cfg.Corpora {
		if c.Name == name {
			return c, nil
		}
	}
	return config.Corpus{}, fmt.Errorf("unknown corpus %q", name)
}

func sources(root string, c config.Corpus) []corpus.Source {
	out := make([]corpus.Source, len(c.Files))
	for i, f := range c.Files {
		out[i] = corpus.Source{Path: filepath.Join(root, f.Path), Schema: f.Schema, Label: eval.Label(f.Label)}
	}
	return out
}

// digestOf is the identity of a corpus for the run counter: the digest of its
// file digests.
func digestOf(files []corpus.File) string {
	h := sha256.New()
	for _, f := range files {
		h.Write([]byte(f.SHA256))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func newGate(cfg config.Config, d Deps) gate.Gate {
	return gate.Gate{
		Env: d.Env,
		Store: gate.Store{
			Read: d.ReadFile, Write: d.WriteFile, Exists: d.Exists,
			Path: filepath.Join(d.Root, cfg.Gate.Counter),
		},
		Guarded: cfg.Gate.Guarded,
	}
}

// job is one corpus run with everything it needs.
type job struct {
	cfg    config.Config
	d      Deps
	req    Request
	corp   config.Corpus
	cases  []eval.Case
	files  []corpus.File
	ticket *gate.Ticket
}

func (j *job) evaluate(ctx context.Context) ([]results.File, error) {
	cfg, d, req := j.cfg, j.d, j.req
	est, err := tokens.New(cfg.Tokens.CharsPerToken)
	if err != nil {
		return nil, fmt.Errorf("token estimator: %w", err)
	}
	timeout, err := cfg.Timeout()
	if err != nil {
		return nil, fmt.Errorf("runner timeout: %w", err)
	}
	runner := eval.Runner{Concurrency: cfg.Runner.Concurrency, Timeout: timeout, Warmup: cfg.Runner.Warmup, Seed: cfg.Runner.Seed}
	base := j.baseFile(ctx)
	var out []results.File
	for _, gc := range cfg.Guards {
		if len(req.Guards) > 0 && !contains(req.Guards, gc.ID) {
			continue
		}
		f, err := j.evaluateGuard(ctx, gc, runner, est, base)
		if err != nil {
			return nil, err
		}
		if err := write(cfg, d, f); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	if len(out) == 0 {
		return nil, errors.New("no guard selected")
	}
	return out, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (j *job) evaluateGuard(ctx context.Context, gc config.Guard, runner eval.Runner, est tokens.Estimator, base results.File) (results.File, error) {
	g, closeFn, err := NewGuard(ctx, gc, j.d)
	if err != nil {
		return results.File{}, fmt.Errorf("guard %s: %w", gc.ID, err)
	}
	defer closeFn()
	noise, err := j.silence(ctx, gc, g)
	if err != nil {
		return results.File{}, err
	}
	out, err := runner.Run(ctx, g, j.cases)
	if err != nil {
		return results.File{}, fmt.Errorf("guard %s: %w", gc.ID, err)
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
	if errs := countErrors(out); errs > 0 {
		f.Warnings = append(f.Warnings, fmt.Sprintf("%d cases ended in a harness or guard error and are counted as errors", errs))
	}
	return f, nil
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

// privateResultsDir keeps the full copy of a held-out result for the
// maintainer. It lies below tmp, which git ignores.
func privateResultsDir() string { return filepath.Join("tmp", "eval", "results-private") }

// write stores a result file. The file of a held-out corpus is public but its
// corpus is private, so it is written without case inputs, and the full copy
// goes to the private directory.
func write(cfg config.Config, d Deps, f results.File) error {
	public := f
	if f.Corpus.Role == results.RoleHeldOut {
		if err := writeTo(d, filepath.Join(d.Root, privateResultsDir()), f); err != nil {
			return err
		}
		public = results.WithoutInputs(f)
	}
	return writeTo(d, filepath.Join(d.Root, cfg.ResultsDir), public)
}

func writeTo(d Deps, dir string, f results.File) error {
	data, err := results.Marshal(f)
	if err != nil {
		return fmt.Errorf("marshal result: %w", err)
	}
	if err := d.MkdirAll(dir); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	name := filepath.Join(dir, results.FileName(f.Corpus.Name, f.Guard.ID))
	if err := d.WriteFile(name, data); err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}
	return nil
}

// baseFile is the part of a result that does not depend on the guard.
func (j *job) baseFile(ctx context.Context) results.File {
	cfg, d, corp, files, ticket := j.cfg, j.d, j.corp, j.files, j.ticket
	counts := corpus.Count(j.cases)
	info := d.Env.Collect(ctx)
	commit, warn := commitInfo(ctx, cfg, d, ticket)
	f := results.File{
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
	if ticket != nil {
		f.HeldOut = gate.Info(*ticket)
	}
	return f
}

func commitInfo(ctx context.Context, cfg config.Config, d Deps, ticket *gate.Ticket) (string, []string) {
	if ticket != nil {
		return ticket.Commit, []string{}
	}
	commit, err := d.Env.GitCommit(ctx)
	if err != nil {
		return "unknown", []string{"git commit unknown: " + err.Error()}
	}
	dirty, err := d.Env.DirtyPaths(ctx, cfg.Gate.Guarded)
	if err != nil || len(dirty) == 0 {
		return commit, []string{}
	}
	return commit, []string{fmt.Sprintf("working tree has %d uncommitted changes in %s, so the commit does not identify the evaluated code",
		len(dirty), strings.Join(cfg.Gate.Guarded, ", "))}
}

// silence runs the silence check on guards that print through a hook. The
// Zaslon guard must be silent, otherwise the run stops: the noise would be a
// harness fault, not a property of the guard.
func (j *job) silence(ctx context.Context, gc config.Guard, g eval.Guard) (string, error) {
	if gc.Kind != "zaslon" && gc.Kind != "hook" {
		return "", nil
	}
	msg, err := checkSilent(ctx, g)
	if err != nil && gc.Kind == "zaslon" {
		return "", fmt.Errorf("guard %s: %w", gc.ID, err)
	}
	if err != nil {
		return err.Error(), nil
	}
	if msg != "" && gc.Kind == "zaslon" {
		return "", fmt.Errorf("guard %s: %s", gc.ID, msg)
	}
	return msg, nil
}
