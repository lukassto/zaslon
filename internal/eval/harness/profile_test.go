package harness

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/lukassto/zaslon/internal/eval/config"
	"github.com/lukassto/zaslon/internal/eval/hookguard"
	"github.com/lukassto/zaslon/internal/eval/hostprofile"
	"github.com/lukassto/zaslon/internal/eval/ledger"
	"github.com/lukassto/zaslon/internal/eval/results"
)

// fakePlacer stands for a placer that writes one file outside the scratch
// directory, like the managed MCP file of a profile with a managed server.
type fakePlacer struct {
	t       *testing.T
	shared  string // the file outside the scratch directory, empty for none
	applied []hostprofile.Profile
	bases   []string
	// keep makes release leave the shared file behind.
	keep bool
	// failApply makes Apply fail after it wrote the shared file and removed it.
	failApply bool
}

func (f *fakePlacer) Apply(p hostprofile.Profile, base string) (func() error, error) {
	if base == "" {
		f.t.Error("the applier needs the scratch directory")
	}
	f.applied, f.bases = append(f.applied, p), append(f.bases, base)
	if f.shared == "" {
		return func() error { return nil }, nil
	}
	if err := os.WriteFile(f.shared, []byte("{}"), 0o600); err != nil {
		return nil, err
	}
	if f.failApply {
		return nil, errors.Join(errors.New("apply failed"), os.Remove(f.shared))
	}
	return func() error {
		if f.keep {
			return errors.New("kept")
		}
		return os.Remove(f.shared)
	}, nil
}

func (f *fakePlacer) Clear() error {
	if f.shared == "" {
		return nil
	}
	if _, err := os.Stat(f.shared); err == nil {
		return errors.New("a managed MCP file is in place")
	}
	return nil
}

// sawShared records, for every call of the hook binary, whether it ran in the
// scratch directory of the configured unit and whether the shared file existed.
type sawShared struct {
	mu    sync.Mutex
	calls []struct{ configured, present bool }
}

func (s *sawShared) process(f *fakePlacer) hookguard.Process {
	return func(_ context.Context, spec hookguard.Spec) (hookguard.Result, error) {
		_, err := os.Stat(f.shared)
		configured := false
		for _, b := range f.bases {
			configured = configured || strings.HasPrefix(spec.Dir, b)
		}
		s.mu.Lock()
		s.calls = append(s.calls, struct{ configured, present bool }{configured, err == nil})
		s.mu.Unlock()
		return hookguard.Result{}, nil
	}
}

const twoGuardCfg = `
runner: {warmup: 0, seed: 3}
results_dir: out
guards:
  - {id: zaslon, kind: zaslon, display: Zaslon, binary: /bin/zaslon}
  - {spec: eval/baselines/b.yaml}
corpora:
  - {name: dev, role: development, host_profile: profile.json, files: [{path: dev.jsonl, schema: policy}]}
`

func profileRun(t *testing.T, f *fakePlacer, cfgText string) (Deps, config.Config) {
	t.Helper()
	d, root, _ := setup(t, false)
	if err := os.WriteFile(filepath.Join(root, "profile.json"), []byte(profileJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := config.Parse([]byte(cfgText))
	if err != nil {
		t.Fatal(err)
	}
	f.t = t
	if f.shared == "" {
		f.shared = filepath.Join(t.TempDir(), "managed-mcp.json")
	}
	d.Profiles = f
	return d, c
}

func TestSharedProfileFileExistsOnlyDuringTheConfiguredUnit(t *testing.T) {
	f := &fakePlacer{}
	d, c := profileRun(t, f, twoGuardCfg)
	seen := &sawShared{}
	d.Process = seen.process(f)
	files, err := Run(context.Background(), c, d, Request{Corpus: "dev"})
	if err != nil || len(files) != 3 {
		t.Fatalf("%v %d", err, len(files))
	}
	configured := 0
	for _, call := range seen.calls {
		if call.configured != call.present {
			t.Fatalf("a hook call of the configured unit %v saw the shared file %v", call.configured, call.present)
		}
		if call.configured {
			configured++
		}
	}
	if configured == 0 {
		t.Fatal("the configured unit made no hook call")
	}
	if _, err := os.Stat(f.shared); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the shared file stays after the run: %v", err)
	}
}

func TestUnitsRefuseToStartWhileASharedProfileFileExists(t *testing.T) {
	for name, guards := range map[string][]string{"default profile": {"zaslon"}, "other guard": {"baseline"}} {
		t.Run(name, func(t *testing.T) {
			f := &fakePlacer{}
			d, c := profileRun(t, f, twoGuardCfg)
			if err := os.WriteFile(f.shared, []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Run(context.Background(), c, d, Request{Corpus: "dev", Guards: guards})
			if err == nil || !strings.Contains(err.Error(), "refusing to start without the configured profile") {
				t.Fatalf("%v", err)
			}
			if len(f.applied) != 0 {
				t.Fatal("the profile was applied")
			}
		})
	}
}

func TestALeftoverOfTheConfiguredUnitStopsTheNextUnit(t *testing.T) {
	// Units run in the planned order: zaslon default, zaslon configured, then
	// the baseline. A configured unit that leaves its file stops the baseline.
	f := &fakePlacer{keep: true}
	d, c := profileRun(t, f, twoGuardCfg)
	_, err := Run(context.Background(), c, d, Request{Corpus: "dev"})
	if err == nil || !strings.Contains(err.Error(), "refusing to start") {
		t.Fatalf("%v", err)
	}
}

func TestAFailedPlacementLeavesNothingBehind(t *testing.T) {
	f := &fakePlacer{failApply: true}
	d, c := profileRun(t, f, zaslonCfg)
	if _, err := Run(context.Background(), c, d, Request{Corpus: "dev"}); err == nil {
		t.Fatal("a failed placement must stop the run")
	}
	if _, err := os.Stat(f.shared); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the shared file stays: %v", err)
	}
}

func TestSelectUnitsByGuardKey(t *testing.T) {
	c, err := config.Parse([]byte(twoGuardCfg))
	if err != nil {
		t.Fatal(err)
	}
	c.Guards[1].ID = "baseline" // the spec is resolved later; only the id matters here.
	all := allUnits(c, c.Corpora[0])
	for name, tc := range map[string]struct {
		only []string
		want string // keys joined, or "error"
	}{
		"all":                   {nil, "zaslon,zaslon@configured,baseline"},
		"guard id":              {[]string{"zaslon"}, "zaslon,zaslon@configured"},
		"configured profile":    {[]string{"zaslon@configured"}, "zaslon@configured"},
		"default profile":       {[]string{"zaslon@default"}, "zaslon"},
		"profile and guard":     {[]string{"baseline", "zaslon@configured"}, "zaslon@configured,baseline"},
		"unknown guard":         {[]string{"nope"}, "error"},
		"unknown profile":       {[]string{"zaslon@other"}, "error"},
		"guard without profile": {[]string{"baseline@configured"}, "error"},
		"one of two unknown":    {[]string{"zaslon", "nope"}, "error"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := selectUnits(all, tc.only)
			if tc.want == "error" {
				if err == nil {
					t.Fatalf("selected %v", keysOf(got))
				}
				return
			}
			if err != nil || strings.Join(keysOf(got), ",") != tc.want {
				t.Fatalf("%v %v", keysOf(got), err)
			}
		})
	}
}

const heldOutProfileCfg = `
runner: {warmup: 0, seed: 3}
results_dir: out
guards:
  - {id: zaslon, kind: zaslon, display: Zaslon, binary: /bin/zaslon}
corpora:
  - {name: ho, role: held-out, host_profile: profile.json, files: [{path: ho.jsonl, schema: heldout}]}
gate: {guarded: [internal/policy], counter: out/heldout-runs.json}
ledger: {path: "~/ledger.jsonl"}
`

func TestConfiguredProfileAloneReplacesItsVoidResult(t *testing.T) {
	f := &fakePlacer{failApply: true}
	d, c := profileRun(t, f, heldOutProfileCfg)
	seal(t, d, d.Root, "zaslon", "zaslon@configured")
	ctx := context.Background()
	// The full run: the configured unit cannot be placed and is void.
	if _, err := Run(ctx, c, d, Request{Corpus: "ho"}); err == nil || !strings.Contains(err.Error(), "zaslon@configured") {
		t.Fatalf("the crash is reported: %v", err)
	}
	// The guard id names both units, and the default one is not void.
	f.failApply = false
	if _, err := Run(ctx, c, d, Request{Corpus: "ho", Guards: []string{"zaslon"}}); !errors.Is(err, ledger.ErrNotVoid) {
		t.Fatalf("%v", err)
	}
	seen := &sawShared{}
	d.Process = seen.process(f)
	files, err := Run(ctx, c, d, Request{Corpus: "ho", Guards: []string{"zaslon@configured"}})
	if err != nil || len(files) != 1 || files[0].Guard.Profile != profileConfigured || files[0].HeldOut.Status != results.StatusScored {
		t.Fatalf("%v %+v", err, files)
	}
	l, _ := ledger.Open(storeOf(c, d), d.Clock)
	last := l.Entries()[len(l.Entries())-1]
	if last.Kind != ledger.KindRun || len(last.Replaces) != 1 || strings.Join(last.Guards, ",") != "zaslon@configured" {
		t.Fatalf("%+v", last)
	}
	for _, call := range seen.calls {
		if !call.configured || !call.present {
			t.Fatalf("a hook call ran outside the configured unit or without its placement: %+v", call)
		}
	}
	if _, err := os.Stat(f.shared); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the shared file stays after the replacement: %v", err)
	}
}
