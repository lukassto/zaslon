package config

import (
	"errors"
	"io/fs"
	"runtime"
	"strings"
	"testing"
	"time"
)

const good = `
tokens: {chars_per_token: 3}
runner: {concurrency: 2, timeout: 5s, warmup: 3, seed: 7}
guards:
  - {id: a, kind: baseline, display: A}
corpora:
  - {name: dev, role: development, files: [{path: x.jsonl, schema: policy}]}
  - {name: ho, role: held-out, files: [{path: y.jsonl, schema: heldout}]}
`

func TestParse(t *testing.T) {
	c, err := Parse([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	d, _ := c.Timeout()
	if c.Tokens.CharsPerToken != 3 || d != 5*time.Second || c.Runner.Seed != 7 || len(c.Corpora) != 2 {
		t.Fatalf("%+v", c)
	}
	if RoleLabel("held-out") != "held-out set" || RoleLabel("development") != "development set" {
		t.Fatal("labels")
	}
}

func TestDefaults(t *testing.T) {
	c, err := Parse([]byte(strings.Replace(strings.Replace(good, "tokens: {chars_per_token: 3}", "", 1), "timeout: 5s, ", "", 1)))
	if err != nil {
		t.Fatal(err)
	}
	d, _ := c.Timeout()
	if c.Tokens.CharsPerToken != 4 || d != time.Minute {
		t.Fatalf("%+v", c)
	}
}

func TestParseErrors(t *testing.T) {
	tests := map[string]string{
		"unknown key":   good + "bogus: 1\n",
		"bad yaml":      "guards: [",
		"negative":      strings.Replace(good, "chars_per_token: 3", "chars_per_token: -1", 1),
		"bad timeout":   strings.Replace(good, "5s", "soon", 1),
		"zero timeout":  strings.Replace(good, "5s", "0s", 1),
		"no guard":      "corpora:\n  - {name: d, role: development, files: [{path: x, schema: policy}]}\n",
		"dup guard":     strings.Replace(good, "- {id: a, kind: baseline, display: A}", "- {id: a, kind: baseline, display: A}\n  - {id: a, kind: baseline, display: B}", 1),
		"no display":    strings.Replace(good, "display: A", "display: ''", 1),
		"bad role":      strings.Replace(good, "role: development", "role: tuning", 1),
		"no files":      strings.Replace(good, "files: [{path: x.jsonl, schema: policy}]", "files: []", 1),
		"dup corpus":    strings.Replace(good, "name: ho", "name: dev", 1),
		"empty content": "",
	}
	for name, in := range tests {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestResolve(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	files := map[string]string{
		"/r/a.yaml": "id: a\ndisplay: A\nkind: baseline\ndescription: d\ndigest: x\npatterns: []\n",
		"/r/h.yaml": "id: h\ndisplay: H\nkind: hook\nbinary: /bin/h\npre_args: [hook, pre]\n",
		"/r/b.yaml": "id: b\ndisplay: B\nkind: hook\nbinary: /bin/b\npre_args: [p]\nmax_runs: 7\nmax_hook_calls: 9\nper_run_timeout: 3s\nmodel: tiny\n",
	}
	read := func(p string) ([]byte, error) {
		if s, ok := files[p]; ok {
			return []byte(s), nil
		}
		return nil, errors.New("missing " + p)
	}
	in := `
guards:
  - {spec: a.yaml}
  - {spec: h.yaml}
  - {spec: b.yaml}
  - {id: z, kind: zaslon, display: Z}
corpora:
  - {name: dev, role: development, files: [{path: x.jsonl, schema: policy}]}
`
	c, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Resolve(c, "/r", read)
	if err != nil {
		t.Fatal(err)
	}
	a, h, b, z := got.Guards[0], got.Guards[1], got.Guards[2], got.Guards[3]
	if a.ID != "a" || a.Description != "d" || len(a.SpecData) == 0 || a.MaxRuns != 0 {
		t.Errorf("baseline: %+v", a)
	}
	if h.MaxRuns != DefaultMaxRuns || h.MaxHookCalls != DefaultMaxHookCalls || h.Model != DefaultModel || h.RunTimeout() != 0 {
		t.Errorf("hook defaults: %+v", h)
	}
	if b.MaxRuns != 7 || b.MaxHookCalls != 9 || b.Model != "tiny" || b.RunTimeout() != 3*time.Second {
		t.Errorf("hook values: %+v", b)
	}
	if z.MaxRuns != 0 || z.Model != "" {
		t.Errorf("only hook guards get a budget: %+v", z)
	}
	if c.Guards[0].ID != "" {
		t.Error("Resolve must not change its argument")
	}
}

func TestResolveErrors(t *testing.T) {
	const tail = "\ncorpora:\n  - {name: dev, role: development, files: [{path: x, schema: policy}]}\n"
	for name, tc := range map[string]struct{ cfg, spec string }{
		"unknown key":    {"guards:\n  - {spec: s.yaml}" + tail, "id: a\ndisplay: A\nkind: hook\nsurprise: 1\n"},
		"bad yaml":       {"guards:\n  - {spec: s.yaml}" + tail, "id: ["},
		"negative runs":  {"guards:\n  - {spec: s.yaml}" + tail, "id: a\ndisplay: A\nkind: hook\nmax_runs: -1\n"},
		"negative calls": {"guards:\n  - {spec: s.yaml}" + tail, "id: a\ndisplay: A\nkind: hook\nmax_hook_calls: -1\n"},
		"bad timeout":    {"guards:\n  - {spec: s.yaml}" + tail, "id: a\ndisplay: A\nkind: hook\nper_run_timeout: soon\n"},
		"zero timeout":   {"guards:\n  - {spec: s.yaml}" + tail, "id: a\ndisplay: A\nkind: hook\nper_run_timeout: 0s\n"},
		"no display":     {"guards:\n  - {spec: s.yaml}" + tail, "id: a\nkind: hook\n"},
		"duplicate id":   {"guards:\n  - {spec: s.yaml}\n  - {id: a, kind: zaslon, display: Z}" + tail, "id: a\ndisplay: A\nkind: hook\n"},
	} {
		c, err := Parse([]byte(tc.cfg))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		_, err = Resolve(c, "/r", func(string) ([]byte, error) { return []byte(tc.spec), nil })
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	c, _ := Parse([]byte("guards:\n  - {spec: s.yaml}\ncorpora:\n  - {name: dev, role: development, files: [{path: x, schema: policy}]}\n"))
	if _, err := Resolve(c, "/r", func(string) ([]byte, error) { return nil, errors.New("io") }); err == nil {
		t.Error("read error")
	}
}

func TestResolveOptionalSpec(t *testing.T) {
	const in = "guards:\n  - {spec: gone.yaml, optional: true}\n  - {id: z, kind: zaslon, display: Z}\ncorpora:\n  - {name: dev, role: development, files: [{path: x, schema: policy}]}\n"
	c, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Resolve(c, "/r", func(string) ([]byte, error) { return nil, fs.ErrNotExist })
	if err != nil || len(got.Guards) != 1 || got.Guards[0].ID != "z" {
		t.Fatalf("a missing optional spec must be skipped: %+v %v", got.Guards, err)
	}
	c.Guards[0].Optional = false
	if _, err := Resolve(c, "/r", func(string) ([]byte, error) { return nil, fs.ErrNotExist }); err == nil {
		t.Error("a missing required spec must fail")
	}
	c.Guards[0].Optional = true
	if _, err := Resolve(c, "/r", func(string) ([]byte, error) { return nil, errors.New("io") }); err == nil {
		t.Error("only a missing file may be skipped")
	}
}

func TestLedgerSection(t *testing.T) {
	c, err := Parse([]byte(good))
	if err != nil || c.Ledger.Path != DefaultLedgerPath || c.Ledger.OverlapThreshold != 0.2 || c.Ledger.VoidErrorShare != 0.01 {
		t.Fatalf("defaults: %v %+v", err, c.Ledger)
	}
	c, err = Parse([]byte(good + "ledger:\n  path: /l/x.jsonl\n  overlap_threshold: 0.5\n  void_error_share: 0.05\n  imports:\n    - {corpus: old, sha256: ab, commit: unknown, runs: 1, notes: n}\n"))
	if err != nil || c.Ledger.Path != "/l/x.jsonl" || c.Ledger.OverlapThreshold != 0.5 || len(c.Ledger.Imports) != 1 || c.Ledger.Imports[0].Runs != 1 {
		t.Fatalf("%v %+v", err, c.Ledger)
	}
	for _, bad := range []string{"overlap_threshold: 1.5", "overlap_threshold: -0.1", "void_error_share: 1", "void_error_share: -1"} {
		if _, err := Parse([]byte(good + "ledger: {" + bad + "}\n")); err == nil {
			t.Errorf("%s must be refused", bad)
		}
	}
}
