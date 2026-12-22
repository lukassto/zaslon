package policy

import (
	"archive/tar"
	"errors"
	"slices"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

func TestBundleRoundTripKeepsTheRuleSet(t *testing.T) {
	t.Parallel()
	b, err := readFiles(t, sourceFiles(t))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	layered, err := New(Options{Bundle: b})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plain.RuleIDs(), layered.RuleIDs()) {
		t.Fatal("a bundle made from the built-in sources changes the rule set")
	}
	d, err := CompareBundles(Options{FS: &fakeFS{}}, nil, b)
	if err != nil {
		t.Fatal(err)
	}
	if d.Changed() || len(d.Guard) > 0 || d.Probes == 0 {
		t.Fatalf("diff of identical rules: %+v", d)
	}
	if b.Version() != "1.2.0" || b.SHA256 == "" {
		t.Errorf("bundle %q %q", b.Version(), b.SHA256)
	}
}

func TestReadBundleRefusesTamperedAndMalformed(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		edit func(*testing.T, map[string][]byte) map[string]byte
		want error
	}{
		"hash mismatch": {func(t *testing.T, f map[string][]byte) map[string]byte {
			t.Helper()
			f["packs/git.yaml"] = append(f["packs/git.yaml"], "\n# x\n"...)
			return nil
		}, ErrBundleInvalid},
		"unlisted file": {func(t *testing.T, f map[string][]byte) map[string]byte {
			t.Helper()
			f["packs/extra.yaml"] = []byte("x")
			return nil
		}, ErrBundleInvalid},
		"missing file": {func(t *testing.T, f map[string][]byte) map[string]byte {
			t.Helper()
			delete(f, "packs/git.yaml")
			return nil
		}, ErrBundleInvalid},
		"path traversal": {func(t *testing.T, f map[string][]byte) map[string]byte {
			t.Helper()
			f["../evil.yaml"] = []byte("x")
			return nil
		}, ErrBundleInvalid},
		"symlink": {func(t *testing.T, f map[string][]byte) map[string]byte {
			t.Helper()
			return map[string]byte{"packs/git.yaml": tar.TypeSymlink}
		}, ErrBundleInvalid},
		"no manifest": {func(t *testing.T, f map[string][]byte) map[string]byte {
			t.Helper()
			delete(f, "manifest.json")
			return nil
		}, ErrBundleInvalid},
		"unknown key in a pack": {func(t *testing.T, f map[string][]byte) map[string]byte {
			t.Helper()
			f["packs/git.yaml"] = append(f["packs/git.yaml"], "\nrun: echo hi\n"...)
			rehash(t, f, nil)
			return nil
		}, ErrBundleInvalid},
		"schema too high": {func(t *testing.T, f map[string][]byte) map[string]byte {
			t.Helper()
			rehash(t, f, func(m *Manifest) { m.Schema = 99 })
			return nil
		}, ErrBundleSchema},
		"binary too old": {func(t *testing.T, f map[string][]byte) map[string]byte {
			t.Helper()
			rehash(t, f, func(m *Manifest) { m.MinBinary = "2.0.0" })
			return nil
		}, ErrBundleBinary},
		"binary too new": {func(t *testing.T, f map[string][]byte) map[string]byte {
			t.Helper()
			rehash(t, f, func(m *Manifest) { m.MaxBinary = "0.9.0" })
			return nil
		}, ErrBundleBinary},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := sourceFiles(t)
			kinds := c.edit(t, files)
			_, err := ReadBundle(bundleArchive(t, files, kinds), testBinary)
			if !errors.Is(err, c.want) {
				t.Fatalf("error %v, want %v", err, c.want)
			}
		})
	}
	if _, err := ReadBundle([]byte("not gzip"), testBinary); !errors.Is(err, ErrBundleInvalid) {
		t.Errorf("garbage: %v", err)
	}
	if _, err := ReadBundle(bundleArchive(t, sourceFiles(t), nil), "dev"); !errors.Is(err, ErrBundleBinary) {
		t.Errorf("dev binary: %v", err)
	}
}

func TestGuardPacksCannotGetWeaker(t *testing.T) {
	t.Parallel()
	edits := map[string]func(*testing.T, map[string][]byte){
		"verdict lowered": func(t *testing.T, f map[string][]byte) {
			t.Helper()
			replaceFirst(t, f, "packs/selfprotect.yaml", "verdict: deny", "verdict: ask")
		},
		"rule removed": func(t *testing.T, f map[string][]byte) {
			t.Helper()
			replaceFirst(t, f, "packs/failclosed.yaml", "id: failclosed.", "id: failclosed.renamed-")
		},
	}
	for name, edit := range edits {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := sourceFiles(t)
			edit(t, files)
			rehash(t, files, nil)
			b, err := readFiles(t, files)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := New(Options{Bundle: b}); !errors.Is(err, ErrBundleWeakensGuard) {
				t.Fatalf("New: %v", err)
			}
		})
	}
}

func TestBundleLayersBelowTheUserPolicyAndShowsInTheDiff(t *testing.T) {
	t.Parallel()
	files := sourceFiles(t)
	replaceFirst(t, files, "packs/selfdisable.yaml", "id: selfdisable.nested-settings-untrusted\n    verdict: deny", "id: selfdisable.nested-settings-untrusted\n    verdict: ask")
	rehash(t, files, nil)
	b, err := readFiles(t, files)
	if err != nil {
		t.Fatal(err)
	}
	call := Call{Tool: "Bash", Command: "claude --settings /tmp/s.json -p x", Cwd: "/work", ProjectDir: "/work", Home: "/home/u"}
	plain, _ := New(Options{})
	layered, err := New(Options{Bundle: b})
	if err != nil {
		t.Fatal(err)
	}
	if got := plain.Evaluate(call, taint.State{}).Verdict; got != Deny {
		t.Fatalf("built-in: %s", got)
	}
	if got := layered.Evaluate(call, taint.State{}).Verdict; got != Ask {
		t.Fatalf("with bundle: %s by %s", got, layered.Evaluate(call, taint.State{}).RuleID)
	}
	// The user policy comes after the bundle and can tighten it again.
	fsys := &fakeFS{files: map[string]string{"/u/policy.yml": "version: 1\nrules:\n  - id: user.no-bypass\n    verdict: deny\n    kind: argv\n    commands: [claude]\n    flag_values_any: [\"/tmp/*\"]\n    value_flags: [--settings]\n    flags_any: [--settings]\n    reason: no\n    intent: x\n    examples:\n      match: [\"claude --settings /tmp/s.json\"]\n      not_match: [\"claude -p x\"]\n"}}
	user, err := New(Options{Bundle: b, FS: fsys, UserPolicy: "/u/policy.yml"})
	if err != nil {
		t.Fatal(err)
	}
	if got := user.Evaluate(call, taint.State{}).Verdict; got != Deny {
		t.Fatalf("with user policy: %s", got)
	}

	d, err := CompareBundles(Options{FS: &fakeFS{}}, nil, b)
	if err != nil {
		t.Fatal(err)
	}
	if d.Count(Deny, Ask) == 0 || d.Weakening == 0 || d.Tightening != 0 || len(d.Guard) != 0 {
		t.Errorf("diff %+v", d)
	}
	back, err := CompareBundles(Options{FS: &fakeFS{}}, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if back.Count(Ask, Deny) != d.Count(Deny, Ask) || back.Weakening != 0 {
		t.Errorf("reverse diff %+v", back)
	}
}

func TestBundleOfAnUnknownPackIsRefused(t *testing.T) {
	t.Parallel()
	files := sourceFiles(t)
	files["packs/novel.yaml"] = []byte("version: 1\npack: novel\nrules: []\n")
	rehash(t, files, nil)
	b, err := readFiles(t, files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(Options{Bundle: b}); !errors.Is(err, ErrBundleBinary) {
		t.Fatalf("New: %v", err)
	}
}

// BenchmarkBundleLoad measures what an installed bundle adds to the start of
// the hook: reading the archive and building the engine from parsed text,
// against the compiled built-in tables.
func BenchmarkBundleLoad(b *testing.B) {
	raw := bundleArchive(b, mustFiles(b), nil)
	b.Run("builtin", func(b *testing.B) {
		for range b.N {
			if _, err := New(Options{}); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("bundle", func(b *testing.B) {
		for range b.N {
			bd, err := ReadBundle(raw, testBinary)
			if err != nil {
				b.Fatal(err)
			}
			if _, err := New(Options{Bundle: bd}); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func mustFiles(tb testing.TB) map[string][]byte {
	tb.Helper()
	files, err := BundleFiles("1.2.0", "", "")
	if err != nil {
		tb.Fatal(err)
	}
	return files
}

func TestListRulesMatchesPackCounts(t *testing.T) {
	t.Parallel()
	packs, err := ListPacks(nil)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := ListRules(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := 0
	for _, p := range packs {
		want += p.Rules
	}
	if len(rules) != want || want == 0 {
		t.Fatalf("ListRules returned %d rules, the packs hold %d", len(rules), want)
	}
	for _, r := range rules {
		if r.ID == "" || r.Pack == "" || r.Verdict == "" {
			t.Fatalf("incomplete rule summary: %+v", r)
		}
	}
}
