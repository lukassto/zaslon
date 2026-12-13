package harness

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/lukassto/zaslon/internal/eval"
	"github.com/lukassto/zaslon/internal/eval/config"
	"github.com/lukassto/zaslon/internal/eval/corpus"
	"github.com/lukassto/zaslon/internal/eval/gate"
	"github.com/lukassto/zaslon/internal/eval/ledger"
	"github.com/lukassto/zaslon/internal/eval/results"
)

// ruleText is the sentence reports print next to the ledger entry.
const ruleText = "The scored result of a guard is the first non-void ledger run entry that lists it; every later run is development data."

// unit is one guard under one host profile: the thing a result file and a
// ledger guard key stand for.
type unit struct {
	gc      config.Guard
	profile string
	key     string
}

const (
	profileDefault    = "default"
	profileConfigured = "configured"
)

// allUnits lists the guards to run, Zaslon twice when the corpus has a host
// profile.
func allUnits(cfg config.Config, corp config.Corpus) []unit {
	var out []unit
	for _, gc := range cfg.Guards {
		if gc.Kind == "zaslon" && corp.HostProfile != "" {
			out = append(out, unit{gc, profileDefault, ledger.GuardKey(gc.ID, profileDefault)},
				unit{gc, profileConfigured, ledger.GuardKey(gc.ID, profileConfigured)})
			continue
		}
		out = append(out, unit{gc, "", ledger.GuardKey(gc.ID, "")})
	}
	return out
}

// selectUnits keeps the units that the -guards entries name, in planned
// order; empty only keeps all. A guard id names every unit of the guard, and
// id@profile names the one unit of that profile, so the configured unit of a
// sealed corpus can be replaced alone. An entry that names no unit is an
// error: running fewer guards than asked for would pass as a complete run.
func selectUnits(all []unit, only []string) ([]unit, error) {
	if len(only) == 0 {
		return all, nil
	}
	var out []unit
	used := map[string]bool{}
	for _, u := range all {
		picked := false
		for _, e := range only {
			if selects(e, u) {
				picked, used[e] = true, true
			}
		}
		if picked {
			out = append(out, u)
		}
	}
	for _, e := range only {
		if !used[e] {
			return nil, fmt.Errorf("-guards %q names no guard of this corpus: use a guard id, or id@%s or id@%s for one profile of a corpus with a host profile", e, profileDefault, profileConfigured)
		}
	}
	return out, nil
}

// selects says whether a -guards entry names a unit. The ledger key of the
// default profile is the bare guard id, so id@default is matched by its
// profile instead of by the key.
func selects(entry string, u unit) bool {
	if entry == u.gc.ID {
		return true
	}
	id, profile, ok := strings.Cut(entry, "@")
	return ok && u.profile != "" && id == u.gc.ID && profile == u.profile
}

func keysOf(us []unit) []string {
	out := make([]string, len(us))
	for i, u := range us {
		out[i] = u.key
	}
	return out
}

// result is the outcome of one unit: a result file, or a void reason when the
// guard crashed.
type result struct {
	u    unit
	file *results.File
	// void is the reason the result does not count, empty for a good one.
	void string
	// err is set for a crash, which is also void.
	err error
}

func filesOf(res []result) []results.File {
	var out []results.File
	for _, r := range res {
		if r.file != nil {
			out = append(out, *r.file)
		}
	}
	return out
}

func crashError(res []result) error {
	var msgs []string
	for _, r := range res {
		if r.err != nil {
			msgs = append(msgs, r.u.key+": "+r.err.Error())
		}
	}
	if len(msgs) == 0 {
		return nil
	}
	return fmt.Errorf("guards crashed and are recorded as void: %s", strings.Join(msgs, "; "))
}

// ledgerRun is what the ledger decided for this invocation.
type ledgerRun struct {
	lg  *ledger.Ledger
	adm ledger.Admission
	// commit is the pinned commit of a recorded run, empty otherwise.
	commit string
	corp   config.Corpus
	sha    string
	// entry and head are known after record.
	entry int
	head  string
}

type runInput struct {
	corp       config.Corpus
	cases      []eval.Case
	files      []corpus.File
	req        Request
	all, units []unit
}

func newLedgerRun(ctx context.Context, cfg config.Config, d Deps, in runInput) (*ledgerRun, error) {
	l := &ledgerRun{corp: in.corp, sha: digestOf(in.files)}
	heldOut := in.corp.Role == "held-out"
	lg, err := ledger.Open(storeOf(cfg, d), d.Clock)
	switch {
	case errors.Is(err, ledger.ErrMissing) && !heldOut:
		return l, nil // CI and development runs have no ledger.
	case err != nil:
		return nil, fmt.Errorf("run ledger: %w", err)
	}
	l.lg = lg
	entries := lg.Entries()
	if err := ledger.CheckOverlap(entries, in.corp.Name, l.sha, ledger.Hashes(in.cases), cfg.Ledger.OverlapThreshold); err != nil {
		return nil, err
	}
	if !heldOut && !ledger.IsSealed(entries, in.corp.Name) {
		return l, nil
	}
	commit, err := gate.Gate{Env: d.Env, Guarded: cfg.Gate.Guarded}.Admit(ctx)
	if err != nil {
		return nil, fmt.Errorf("held-out gate: %w", err)
	}
	req := ledger.Request{
		Corpus: in.corp.Name, SHA: l.sha, HeldOut: heldOut, Commit: commit, All: keysOf(in.all), Rerun: in.req.Rerun,
	}
	if len(in.req.Guards) > 0 {
		req.Requested = keysOf(in.units)
	}
	if l.adm, err = ledger.Admit(entries, req); err != nil {
		return nil, err
	}
	l.commit = commit
	return l, nil
}

func storeOf(cfg config.Config, d Deps) ledger.Store {
	return ledger.Store{Path: LedgerPath(cfg, d.Home), Read: d.ReadFile, Exists: d.Exists, Append: d.AppendFile}
}

// LedgerPath is the ledger file of a configuration, with "~/" expanded.
func LedgerPath(cfg config.Config, home string) string {
	p := cfg.Ledger.Path
	if rest, ok := strings.CutPrefix(p, "~/"); ok && home != "" {
		return home + "/" + rest
	}
	return p
}

// recorded says whether this invocation writes a run entry.
func (l *ledgerRun) recorded() bool { return l.adm.Entry }

// status is the status of a unit's result in a recorded run.
func (l *ledgerRun) status(r result) string {
	switch {
	case r.void != "":
		return results.StatusVoid
	case contains(l.adm.Scored, r.u.key):
		return results.StatusScored
	}
	return results.StatusDevelopment
}

// record appends the run entry and one void entry per void guard. It runs
// before any result file is written, so a refused ledger leaves no result.
func (l *ledgerRun) record(res []result) error {
	if !l.recorded() {
		return nil
	}
	units := make([]unit, len(res))
	for i, r := range res {
		units[i] = r.u
	}
	run, err := l.lg.Append(ledger.Entry{
		Kind: ledger.KindRun, Corpus: l.corp.Name, CorpusSHA: l.sha, Commit: l.commit,
		Guards: keysOf(units), ImageDigest: imageOf(res), Replaces: l.adm.Replaces,
	})
	if err != nil {
		return fmt.Errorf("recording the run: %w", err)
	}
	for _, r := range res {
		if r.void == "" {
			continue
		}
		if _, err := l.lg.Append(ledger.Entry{Kind: ledger.KindVoid, Corpus: l.corp.Name, RunSeq: run.Seq, Guard: r.u.key, Reason: r.void}); err != nil {
			return fmt.Errorf("recording a void result: %w", err)
		}
	}
	l.entry, l.head = run.Seq, l.lg.Head()
	return nil
}

func imageOf(res []result) string {
	for _, r := range res {
		if r.file != nil {
			return r.file.Meta.ImageDigest
		}
	}
	return ""
}

// heldOut builds the audit trail of a result file.
func (l *ledgerRun) heldOut(r result) *results.HeldOutInfo {
	return &results.HeldOutInfo{
		Commit: l.commit, Evaluations: l.adm.Evaluations + 1, AtCommit: l.adm.AtCommit + 1, Rule: ruleText,
		Status: l.status(r), LedgerEntry: l.entry, LedgerHead: l.head,
	}
}
