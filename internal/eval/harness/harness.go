// Package harness runs the evaluation: it loads a corpus, applies the
// held-out gate and the run ledger, runs every configured guard, computes the
// metrics, writes one result file per guard and prints the report. It is the
// only package that knows all the others, and it takes the outside world as
// Deps.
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
	"github.com/lukassto/zaslon/internal/eval/hookguard"
	"github.com/lukassto/zaslon/internal/eval/hostprofile"
	"github.com/lukassto/zaslon/internal/eval/report"
	"github.com/lukassto/zaslon/internal/eval/results"
	"github.com/lukassto/zaslon/internal/eval/runenv"
)

// HarnessID names the harness and its result layout in every result file.
const HarnessID = "zaslon-eval/1"

// Deps is the outside world of a run.
type Deps struct {
	Env       runenv.Env
	Root      string
	ReadFile  func(string) ([]byte, error)
	WriteFile func(path string, data []byte) error
	// AppendFile adds to the end of a file, creating it and its directory.
	AppendFile func(path string, data []byte) error
	Exists     func(string) bool
	MkdirAll   func(string) error
	MkdirTemp  func(dir, pattern string) (string, error)
	RemoveAll  func(string) error
	Clock      func() time.Time
	Process    hookguard.Process
	BuildEnv   []string
	// Home is the home directory that "~/" in the ledger path stands for.
	Home string
	// Profiles puts a host profile in place. A run of the configured profile
	// needs it, and every other unit starts only after its Clear passed.
	Profiles Placer
	Out      io.Writer
}

// Placer puts the servers of a host profile in place for the configured
// profile of a Zaslon guard. Most of a profile goes into the scratch
// directory of the guard, but a managed server goes where the hook reads the
// managed file of the platform, which every process on the machine sees.
type Placer interface {
	// Apply writes the files of p for the scratch directory base and returns
	// the function that removes what it wrote outside base. On an error it
	// leaves nothing outside base.
	Apply(p hostprofile.Profile, base string) (release func() error, err error)
	// Clear fails while a file that Apply writes outside a scratch directory
	// exists, so a unit that must not see the profile refuses to start.
	Clear() error
}

// Request is one invocation.
type Request struct {
	Corpus string
	// Guards limits the run to these guard ids. Empty means all.
	Guards []string
	// Rerun labels the result of a held-out corpus as development data. A
	// sealed corpus has no rerun.
	Rerun bool
}

// Run evaluates the requested corpus and returns the result files it wrote.
func Run(ctx context.Context, cfg config.Config, d Deps, req Request) ([]results.File, error) {
	cfg, err := config.Resolve(cfg, d.Root, d.ReadFile)
	if err != nil {
		return nil, fmt.Errorf("resolving guards: %w", err)
	}
	j, units, err := prepare(ctx, cfg, d, req)
	if err != nil {
		return nil, err
	}
	res, err := j.evaluate(ctx, units)
	if err != nil {
		return nil, err
	}
	if err := j.led.record(res); err != nil {
		return nil, err
	}
	if err := writeAll(cfg, d, res, j.led); err != nil {
		return nil, err
	}
	written := filesOf(res)
	if err := report.Render(d.Out, written); err != nil {
		return nil, fmt.Errorf("rendering report: %w", err)
	}
	return written, crashError(res)
}

// prepare loads the corpus, plans the guards and asks the ledger for
// permission, so nothing runs before the ledger agreed.
func prepare(ctx context.Context, cfg config.Config, d Deps, req Request) (*job, []unit, error) {
	corp, err := find(cfg, req.Corpus)
	if err != nil {
		return nil, nil, err
	}
	cases, files, err := corpus.LoadAll(d.ReadFile, sources(d.Root, corp))
	if err != nil {
		return nil, nil, fmt.Errorf("loading corpus %s: %w", corp.Name, err)
	}
	prof, err := loadProfile(d, corp)
	if err != nil {
		return nil, nil, err
	}
	all := allUnits(cfg, corp)
	units, err := selectUnits(all, req.Guards)
	if err != nil {
		return nil, nil, err
	}
	if len(units) == 0 {
		return nil, nil, errors.New("no guard selected")
	}
	in := runInput{corp: corp, cases: cases, files: files, req: req, all: all, units: units}
	led, err := newLedgerRun(ctx, cfg, d, in)
	if err != nil {
		return nil, nil, err
	}
	return &job{cfg: cfg, d: d, corp: corp, cases: cases, files: files, led: led, prof: prof}, units, nil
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

// digestOf is the identity of a corpus in the ledger: the digest of its file
// digests.
func digestOf(files []corpus.File) string {
	h := sha256.New()
	for _, f := range files {
		h.Write([]byte(f.SHA256))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func loadProfile(d Deps, c config.Corpus) (*hostprofile.Profile, error) {
	if c.HostProfile == "" {
		return nil, nil //nolint:nilnil // no profile configured is a normal answer.
	}
	data, err := d.ReadFile(filepath.Join(d.Root, c.HostProfile))
	if err != nil {
		return nil, fmt.Errorf("reading host profile: %w", err)
	}
	p, problems := hostprofile.Parse(data)
	if len(problems) > 0 {
		return nil, fmt.Errorf("host profile %s is not valid:\n%s", c.HostProfile, hostprofile.Format(problems))
	}
	return &p, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func commitInfo(ctx context.Context, cfg config.Config, d Deps, led *ledgerRun) (string, []string) {
	if led.commit != "" {
		return led.commit, []string{}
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
