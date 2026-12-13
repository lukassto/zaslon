package harness

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/eval/config"
	"github.com/lukassto/zaslon/internal/eval/corpus"
	"github.com/lukassto/zaslon/internal/eval/hookguard"
	"github.com/lukassto/zaslon/internal/eval/hostprofile"
	"github.com/lukassto/zaslon/internal/eval/ledger"
	"github.com/lukassto/zaslon/internal/eval/results"
)

func initLedger(t *testing.T, d Deps) *ledger.Ledger {
	t.Helper()
	l, err := ledger.Init(storeOf(cfg(t), d), d.Clock, nil)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// seal appends the sealed and freeze entries of the held-out test corpus.
func seal(t *testing.T, d Deps, root string, guards ...string) *ledger.Ledger {
	t.Helper()
	l := initLedger(t, d)
	data, err := os.ReadFile(filepath.Join(root, "ho.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	cases, f, err := corpus.Load("ho.jsonl", corpus.SchemaHeldOut, data)
	if err != nil {
		t.Fatal(err)
	}
	sha := digestOf([]corpus.File{f})
	if _, err := l.Append(ledger.Sealed("ho", sha, cases, 2, map[string]int{"parse": 1}, "")); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append(ledger.Entry{Kind: ledger.KindFreeze, Corpus: "ho", Commit: "deadbeef", Guards: guards}); err != nil {
		t.Fatal(err)
	}
	return l
}

func read(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func kinds(l *ledger.Ledger) []ledger.Kind {
	out := make([]ledger.Kind, 0, len(l.Entries()))
	for _, e := range l.Entries() {
		out = append(out, e.Kind)
	}
	return out
}

func TestHeldOutNeedsTheLedger(t *testing.T) {
	d, root, _ := setup(t, false)
	_, err := Run(context.Background(), cfg(t), d, Request{Corpus: "ho"})
	if !errors.Is(err, ledger.ErrMissing) || !strings.Contains(err.Error(), "-init-ledger") {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "out")); err == nil {
		t.Fatal("no results without a ledger")
	}
}

func TestHeldOutIsRecordedOnceAndRerunIsDevelopment(t *testing.T) {
	d, root, out := setup(t, false)
	initLedger(t, d)
	files, err := Run(context.Background(), cfg(t), d, Request{Corpus: "ho"})
	if err != nil || files[0].HeldOut == nil {
		t.Fatalf("%v", err)
	}
	h := files[0].HeldOut
	if h.Status != results.StatusScored || h.LedgerEntry != 2 || h.Commit != "deadbeef" || h.Evaluations != 1 || h.LedgerHead == "" {
		t.Fatalf("%+v", h)
	}
	if !strings.Contains(out.String(), "Ledger run entry 2") {
		t.Fatal(out.String())
	}
	scored := read(t, root, "out/ho-baseline.json")
	if _, err := Run(context.Background(), cfg(t), d, Request{Corpus: "ho"}); !errors.Is(err, ledger.ErrRepeat) {
		t.Fatalf("a second run at the same commit: %v", err)
	}
	files, err = Run(context.Background(), cfg(t), d, Request{Corpus: "ho", Rerun: true})
	if err != nil || files[0].HeldOut.Status != results.StatusDevelopment || files[0].HeldOut.Evaluations != 2 {
		t.Fatalf("%v %+v", err, files)
	}
	if read(t, root, "out/ho-baseline.json") != scored {
		t.Fatal("a development rerun must not touch the scored result file")
	}
	if !strings.Contains(read(t, root, "tmp/eval/results-private/ho-baseline.development.json"), `"status": "development"`) {
		t.Fatal("the rerun belongs in the private directory")
	}
	l, _ := ledger.Open(storeOf(cfg(t), d), d.Clock)
	if got := kinds(l); len(got) != 3 || got[1] != ledger.KindRun || got[2] != ledger.KindRun {
		t.Fatalf("%v", got)
	}
}

func TestDevelopmentRunNeedsNoLedger(t *testing.T) {
	d, _, _ := setup(t, false)
	if _, err := Run(context.Background(), cfg(t), d, Request{Corpus: "dev"}); err != nil {
		t.Fatal(err)
	}
}

func TestDamagedLedgerStopsEveryRun(t *testing.T) {
	d, root, _ := setup(t, false)
	initLedger(t, d)
	if err := os.WriteFile(filepath.Join(root, "ledger.jsonl"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), cfg(t), d, Request{Corpus: "dev"}); !errors.Is(err, ledger.ErrCorrupt) {
		t.Fatalf("%v", err)
	}
}

func TestSealedCorpusRules(t *testing.T) {
	d, root, _ := setup(t, false)
	seal(t, d, root, "baseline")
	ctx := context.Background()
	if _, err := Run(ctx, cfg(t), d, Request{Corpus: "copy"}); !errors.Is(err, ledger.ErrOverlap) {
		t.Fatalf("a copy of a sealed corpus under another name: %v", err)
	}
	if _, err := Run(ctx, cfg(t), d, Request{Corpus: "ho", Rerun: true}); !errors.Is(err, ledger.ErrRerun) {
		t.Fatalf("no rerun of a sealed corpus: %v", err)
	}
	files, err := Run(ctx, cfg(t), d, Request{Corpus: "ho"})
	if err != nil || files[0].HeldOut.Status != results.StatusScored {
		t.Fatalf("%v", err)
	}
	scored := read(t, root, "out/ho-baseline.json")
	for _, want := range []string{`"status": "scored"`, `"ledger_entry": 4`, `"role": "held-out set"`, `"evaluations_of_this_file": 1`} {
		if !strings.Contains(scored, want) {
			t.Errorf("scored result lacks %s:\n%s", want, scored)
		}
	}
	files, err = Run(ctx, cfg(t), d, Request{Corpus: "ho"})
	if err != nil || files[0].HeldOut.Status != results.StatusDevelopment {
		t.Fatalf("a later run is labelled development: %v", err)
	}
	if read(t, root, "out/ho-baseline.json") != scored {
		t.Fatal("the scored file must stay as it was")
	}
	l, _ := ledger.Open(storeOf(cfg(t), d), d.Clock)
	e, ok := ledger.Scored(l.Entries(), "ho", "baseline")
	if !ok || e.Seq != 4 {
		t.Fatalf("the first run entry is the scored one: %+v", e)
	}
}

func TestSealedCorpusNeedsFreezeAndGuardSet(t *testing.T) {
	d, root, _ := setup(t, false)
	l := initLedger(t, d)
	data, _ := os.ReadFile(filepath.Join(root, "ho.jsonl"))
	cases, f, _ := corpus.Load("ho.jsonl", corpus.SchemaHeldOut, data)
	if _, err := l.Append(ledger.Sealed("ho", digestOf([]corpus.File{f}), cases, 1, nil, "")); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), cfg(t), d, Request{Corpus: "ho"}); !errors.Is(err, ledger.ErrNotFrozen) {
		t.Fatalf("%v", err)
	}
	if _, err := l.Append(ledger.Entry{Kind: ledger.KindFreeze, Corpus: "ho", Guards: []string{"baseline", "tool-a"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), cfg(t), d, Request{Corpus: "ho"}); !errors.Is(err, ledger.ErrGuardSet) {
		t.Fatalf("%v", err)
	}
}

// voidCfg runs the baseline and a hook guard on the held-out corpus.
func voidCfg(t *testing.T, root string) config.Config {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "eval", "baselines", "h.yaml"), []byte(hookSpec), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := config.Parse([]byte(strings.Replace(cfgYAML, "guards:\n", "guards:\n  - {spec: eval/baselines/h.yaml}\n", 1)))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestVoidGuardIsRecordedAndReplacedOnce(t *testing.T) {
	d, root, _ := setup(t, false)
	seal(t, d, root, "baseline", "tool-a")
	c := voidCfg(t, root)
	ctx := context.Background()
	d.Process = func(context.Context, hookguard.Spec) (hookguard.Result, error) {
		return hookguard.Result{}, errors.New("spawn failed")
	}
	files, err := Run(ctx, c, d, Request{Corpus: "ho"})
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]string{}
	for _, f := range files {
		status[f.Guard.ID] = f.HeldOut.Status
	}
	if status["baseline"] != results.StatusScored || status["tool-a"] != results.StatusVoid {
		t.Fatalf("%v", status)
	}
	if _, err := os.Stat(filepath.Join(root, "out", "ho-tool-a.json")); err == nil {
		t.Fatal("a void result is not published")
	}
	l, _ := ledger.Open(storeOf(c, d), d.Clock)
	if got := kinds(l); got[len(got)-1] != ledger.KindVoid || got[len(got)-2] != ledger.KindRun {
		t.Fatalf("%v", got)
	}
	// Only the void guard may run again, and a healthy one may not.
	if _, err := Run(ctx, c, d, Request{Corpus: "ho", Guards: []string{"baseline"}}); !errors.Is(err, ledger.ErrNotVoid) {
		t.Fatalf("%v", err)
	}
	d.Process = func(context.Context, hookguard.Spec) (hookguard.Result, error) { return hookguard.Result{}, nil }
	files, err = Run(ctx, c, d, Request{Corpus: "ho", Guards: []string{"tool-a"}})
	if err != nil || files[0].HeldOut.Status != results.StatusScored {
		t.Fatalf("%v %+v", err, files)
	}
	l, _ = ledger.Open(storeOf(c, d), d.Clock)
	if e := l.Entries()[len(l.Entries())-1]; len(e.Replaces) != 1 {
		t.Fatalf("the run records what it replaces: %+v", e)
	}
	if _, err := Run(ctx, c, d, Request{Corpus: "ho", Guards: []string{"tool-a"}}); !errors.Is(err, ledger.ErrNotVoid) {
		t.Fatalf("one replacement only: %v", err)
	}
}

func TestCrashOfOneGuardIsVoidNotAbort(t *testing.T) {
	d, root, _ := setup(t, false)
	seal(t, d, root, "baseline", "tool-a")
	c := voidCfg(t, root)
	d.MkdirTemp = func(_, pattern string) (string, error) {
		if strings.HasPrefix(pattern, "hookguard-eval-") {
			return "", errors.New("disk full")
		}
		return t.TempDir(), nil
	}
	files, err := Run(context.Background(), c, d, Request{Corpus: "ho"})
	if err == nil || !strings.Contains(err.Error(), "tool-a") {
		t.Fatalf("the crash is reported: %v", err)
	}
	if len(files) != 1 || files[0].Guard.ID != "baseline" {
		t.Fatalf("the other guard finishes: %+v", files)
	}
	l, _ := ledger.Open(storeOf(c, d), d.Clock)
	last := l.Entries()[len(l.Entries())-1]
	if last.Kind != ledger.KindVoid || last.Guard != "tool-a" || last.Reason != "crash" {
		t.Fatalf("%+v", last)
	}
}

const zaslonCfg = `
runner: {warmup: 0, seed: 3}
results_dir: out
guards:
  - {id: zaslon, kind: zaslon, display: Zaslon, binary: /bin/zaslon}
corpora:
  - {name: dev, role: development, host_profile: profile.json, files: [{path: dev.jsonl, schema: policy}]}
`

const profileJSON = `{"version":1,"servers":[{"name":"files","scope":"user","source":"/Users/dev/.claude.json","definition":{"type":"stdio","command":"npx"}}]}`

func TestZaslonRunsInBothProfiles(t *testing.T) {
	d, root, _ := setup(t, false)
	if err := os.WriteFile(filepath.Join(root, "profile.json"), []byte(profileJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := config.Parse([]byte(zaslonCfg))
	if err != nil {
		t.Fatal(err)
	}
	var applied []hostprofile.Profile
	d.ApplyProfile = func(p hostprofile.Profile, base string) error {
		if base == "" {
			t.Error("the applier needs the scratch directory")
		}
		applied = append(applied, p)
		return nil
	}
	files, err := Run(context.Background(), c, d, Request{Corpus: "dev"})
	if err != nil || len(files) != 2 {
		t.Fatalf("%v %d", err, len(files))
	}
	if len(applied) != 1 || applied[0].Servers[0].Name != "files" {
		t.Fatalf("the profile is applied once, to the configured run: %+v", applied)
	}
	if files[0].Guard.Display != "Zaslon (default)" || files[0].Guard.Profile != "" || files[1].Guard.Display != "Zaslon (configured)" || files[1].Guard.Profile != "configured" {
		t.Fatalf("%+v %+v", files[0].Guard, files[1].Guard)
	}
	for _, n := range []string{"out/dev-zaslon.json", "out/dev-zaslon-configured.json"} {
		if !strings.Contains(read(t, root, n), `"worst_case"`) {
			t.Errorf("%s lacks the report sections", n)
		}
	}
}

func TestConfiguredProfileNeedsApplierAndValidFile(t *testing.T) {
	d, root, _ := setup(t, false)
	c, _ := config.Parse([]byte(zaslonCfg))
	if _, err := Run(context.Background(), c, d, Request{Corpus: "dev"}); err == nil {
		t.Fatal("a missing profile file must stop the run")
	}
	if err := os.WriteFile(filepath.Join(root, "profile.json"), []byte(`{"version":1,"servers":[{"name":"x"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), c, d, Request{Corpus: "dev"}); err == nil || !strings.Contains(err.Error(), "not valid") {
		t.Fatalf("%v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "profile.json"), []byte(profileJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), c, d, Request{Corpus: "dev"}); err == nil || !strings.Contains(err.Error(), "applier") {
		t.Fatalf("%v", err)
	}
}

func appendFile(p string, b []byte) error {
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(b)
	return err
}

func TestAdminInitSealFreeze(t *testing.T) {
	d, root, _ := setup(t, false)
	c := cfg(t)
	counter := `{"schema":1,"entries":[{"sha256":"abc","commit":"c1","runs":1}]}`
	if err := os.MkdirAll(filepath.Join(root, "out"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "out", "heldout-runs.json"), []byte(counter), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Ledger.Imports = []config.Import{{Corpus: "old", SHA256: "def", Commit: "unknown", Runs: 1, Notes: "scratch copy"}}
	l, err := InitLedger(c, d)
	if err != nil || len(l.Entries()) != 3 || l.Entries()[1].CorpusSHA != "abc" || l.Entries()[2].Corpus != "old" {
		t.Fatalf("%v %+v", err, l.Entries())
	}
	if _, err := InitLedger(c, d); !errors.Is(err, ledger.ErrExists) {
		t.Fatalf("%v", err)
	}
	if _, err := Freeze(context.Background(), c, d, "ho"); err == nil {
		t.Fatal("freeze needs a seal")
	}
	e, err := Seal(c, d, SealInput{Corpus: "ho", Rounds: 3, Defects: map[string]int{"parse": 2}})
	if err != nil || e.Kind != ledger.KindSealed || len(e.CaseHashes) != 2 || e.Rounds != 3 {
		t.Fatalf("%v %+v", err, e)
	}
	if _, err := Seal(c, d, SealInput{Corpus: "ho"}); err == nil {
		t.Fatal("sealed twice")
	}
	f, err := Freeze(context.Background(), c, d, "ho")
	if err != nil || f.Commit != "deadbeef" || len(f.Guards) != 1 || f.Guards[0] != "baseline" {
		t.Fatalf("%v %+v", err, f)
	}
	if strings.Contains(read(t, root, "ledger.jsonl"), "git push") {
		t.Fatal("the ledger must hold hashes, never case text")
	}
}
