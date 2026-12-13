package harness

import (
	"context"
	"errors"
	"fmt"

	"github.com/lukassto/zaslon/internal/eval/config"
	"github.com/lukassto/zaslon/internal/eval/corpus"
	"github.com/lukassto/zaslon/internal/eval/gate"
	"github.com/lukassto/zaslon/internal/eval/ledger"
)

// InitLedger creates the ledger. It imports the entries of the retired counter
// file, when there is one, and the evaluations the configuration lists, then
// returns the new ledger.
func InitLedger(cfg config.Config, d Deps) (*ledger.Ledger, error) {
	imports, err := counterImports(cfg, d)
	if err != nil {
		return nil, err
	}
	for _, i := range cfg.Ledger.Imports {
		imports = append(imports, ledger.Entry{Corpus: i.Corpus, CorpusSHA: i.SHA256, Commit: i.Commit, Runs: i.Runs, Notes: i.Notes})
	}
	l, err := ledger.Init(storeOf(cfg, d), d.Clock, imports)
	if err != nil {
		return nil, fmt.Errorf("creating the ledger: %w", err)
	}
	return l, nil
}

// counterImports reads the retired counter file, when the configuration names
// one and it exists.
func counterImports(cfg config.Config, d Deps) ([]ledger.Entry, error) {
	path := d.Root + "/" + cfg.Gate.Counter
	if cfg.Gate.Counter == "" || !d.Exists(path) {
		return nil, nil
	}
	data, err := d.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading the counter file: %w", err)
	}
	return ledger.ImportCounter(data)
}

// SealInput is what the sealed entry records besides the manifest.
type SealInput struct {
	Corpus  string
	Rounds  int
	Defects map[string]int
	Notes   string
}

// Seal appends the sealed entry of a configured corpus: its digest and one
// hash per normalised case input. The corpus itself is not copied.
func Seal(cfg config.Config, d Deps, in SealInput) (ledger.Entry, error) {
	corp, err := find(cfg, in.Corpus)
	if err != nil {
		return ledger.Entry{}, err
	}
	cases, files, err := corpus.LoadAll(d.ReadFile, sources(d.Root, corp))
	if err != nil {
		return ledger.Entry{}, fmt.Errorf("loading corpus %s: %w", corp.Name, err)
	}
	lg, err := ledger.Open(storeOf(cfg, d), d.Clock)
	if err != nil {
		return ledger.Entry{}, fmt.Errorf("run ledger: %w", err)
	}
	if ledger.IsSealed(lg.Entries(), corp.Name) {
		return ledger.Entry{}, errors.New("corpus is already sealed")
	}
	e, err := lg.Append(ledger.Sealed(corp.Name, digestOf(files), cases, in.Rounds, in.Defects, in.Notes))
	if err != nil {
		return ledger.Entry{}, fmt.Errorf("writing the sealed entry: %w", err)
	}
	return e, nil
}

// Freeze appends the freeze entry of a sealed corpus: the commit, which must
// be clean, the guard keys of the one run and the image digest.
func Freeze(ctx context.Context, cfg config.Config, d Deps, name string) (ledger.Entry, error) {
	corp, err := find(cfg, name)
	if err != nil {
		return ledger.Entry{}, err
	}
	cfg, err = config.Resolve(cfg, d.Root, d.ReadFile)
	if err != nil {
		return ledger.Entry{}, fmt.Errorf("resolving guards: %w", err)
	}
	lg, err := ledger.Open(storeOf(cfg, d), d.Clock)
	if err != nil {
		return ledger.Entry{}, fmt.Errorf("run ledger: %w", err)
	}
	if !ledger.IsSealed(lg.Entries(), name) {
		return ledger.Entry{}, errors.New("only a sealed corpus can be frozen")
	}
	commit, err := gate.Gate{Env: d.Env, Guarded: cfg.Gate.Guarded}.Admit(ctx)
	if err != nil {
		return ledger.Entry{}, fmt.Errorf("freeze gate: %w", err)
	}
	e, err := lg.Append(ledger.Entry{
		Kind: ledger.KindFreeze, Corpus: name, Commit: commit,
		Guards: keysOf(planUnits(cfg, corp, nil)), ImageDigest: d.Env.Collect(ctx).ImageDigest,
	})
	if err != nil {
		return ledger.Entry{}, fmt.Errorf("writing the freeze entry: %w", err)
	}
	return e, nil
}
