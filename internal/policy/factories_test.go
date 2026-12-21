package policy

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

// TestRegistryRejectsBadSpecs builds one invalid rule of every kind and checks
// that the error names the problem.
func TestRegistryRejectsBadSpecs(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	d := &deps{cfg: e.cfg, lists: map[string][]string{}, targets: e.targets, access: e.access}
	reg := DefaultRegistry()
	base := RuleSpec{ID: "x.r", Verdict: Ask, Reason: "r"}
	tests := []struct {
		name string
		mod  func(s *RuleSpec)
		want string
	}{
		{"unknown kind", func(s *RuleSpec) { s.Kind = "nope" }, "unknown kind"},
		{"bad verdict", func(s *RuleSpec) { s.Verdict = "maybe" }, "verdict"},
		{"no reason", func(s *RuleSpec) { s.Reason = "" }, "reason"},
		{"bad placeholder", func(s *RuleSpec) { s.Commands = []string{"a"}; s.Intent = "{nope}" }, "placeholder"},
		{"bad access", func(s *RuleSpec) { s.PathsAny = []string{"x"}; s.Access = "sideways" }, "access"},
		{"bad class", func(s *RuleSpec) { s.TargetClassAny = []string{"moon"} }, "target class"},
		{"verb and words", func(s *RuleSpec) { s.VerbAny = []string{"a"}; s.Words = []string{"b"} }, "exclusive"},
		{"flag values alone", func(s *RuleSpec) { s.FlagValuesAny = []string{"a"} }, "flags_any"},
		{"no matcher", func(s *RuleSpec) {}, "no matcher"},
		{"unknown list", func(s *RuleSpec) { s.Commands = []string{"@nope"} }, "@nope"},
		{"pipe without sources", func(s *RuleSpec) { s.Kind = "pipe_exec" }, "required"},
		{"pipe bad check", func(s *RuleSpec) {
			s.Kind = "pipe_exec"
			s.Sources = []string{"a"}
			s.Sinks = []string{"b"}
			s.Check = "x"
		}, "pipe check"},
		{"secret pipe without sinks", func(s *RuleSpec) { s.Kind = "secret_pipe" }, "required"},
		{"credential allow", func(s *RuleSpec) { s.Kind = "credential"; s.Verdict = Allow }, "ask or deny"},
		{"credential bad check", func(s *RuleSpec) { s.Kind = "credential"; s.Check = "x" }, "credential check"},
		{"interp bad pattern", func(s *RuleSpec) { s.Kind = "interpreter"; s.Patterns = []string{"("} }, "pattern"},
		{"interp bad check", func(s *RuleSpec) { s.Kind = "interpreter"; s.Check = "huge" }, "interpreter check"},
		{"interp nothing", func(s *RuleSpec) { s.Kind = "interpreter" }, "required"},
		{"fail closed bad check", func(s *RuleSpec) { s.Kind = "fail_closed"; s.Check = "x" }, "fail-closed"},
		{"allow without exact", func(s *RuleSpec) { s.Kind = "allow_exact"; s.Verdict = Allow }, "exact"},
		{"nested list", func(s *RuleSpec) { s.Commands = []string{"@a"} }, "nests"},
	}
	for _, tc := range tests {
		spec := base
		tc.mod(&spec)
		dd := d
		if tc.name == "nested list" {
			dd = &deps{cfg: d.cfg, lists: map[string][]string{"a": {"@a"}}, targets: d.targets, access: d.access}
		}
		_, err := reg.build(&spec, dd)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
}

// TestPolicyMatchers exercises the matcher kinds that no built-in rule uses
// through a user policy.
func TestPolicyMatchers(t *testing.T) {
	t.Parallel()
	user := `
version: 1
rules:
  - id: user.tool-only
    tools: [WebFetch]
    hosts_any: ["*.badhost.example"]
    verdict: deny
    reason: "{tool} to {host} is not allowed."
    examples:
      match: ["WebFetch:https://x.badhost.example/a"]
      not_match: ["WebFetch:https://good.example/a"]
  - id: user.flags-all
    commands: [mytool]
    flags_all: [--force, --yes]
    verdict: ask
    reason: "{cmd} with both flags."
    examples:
      match: ["mytool --force --yes"]
      not_match: ["mytool --force"]
  - id: user.wrapped
    commands: [mytool]
    wrappers_any: [nohup]
    verdict: ask
    reason: "{cmd} through {verb}."
    examples:
      match: ["nohup mytool run"]
      not_match: ["mytool run"]
  - id: user.no-secrets-dir
    paths_any: ["secrets/**"]
    access: read
    verdict: ask
    reason: "{cmd} reads {path}."
    examples:
      match: ["cat secrets/key.txt", "Read:/work/proj/secrets/a"]
      not_match: ["echo hi > secrets/a", "cat public/key.txt"]
  - id: user.only-docs
    commands: [rsync]
    operands_none: ["docs/*"]
    verdict: ask
    reason: "{cmd} outside docs."
    examples:
      match: ["rsync src/a dest/"]
      not_match: ["rsync docs/a dest/"]
  - id: user.not-secret
    commands: [cp]
    paths_none: ["secrets/**"]
    verdict: ask
    reason: "{cmd} copies something that is not in secrets."
    examples:
      match: ["cp a b"]
      not_match: ["cp secrets/a b"]
`
	e, err := policyEngine(t, user, "")
	if err != nil {
		t.Fatal(err)
	}
	if d := e.Evaluate(bash("mytool --force --yes"), taint.State{}); d.RuleID != "user.flags-all" {
		t.Errorf("flags_all: %+v", d)
	}
	if d := e.Evaluate(Call{Tool: "WebFetch", URL: "https://x.badhost.example/", Cwd: testCwd}, taint.State{}); d.RuleID != "user.tool-only" || !strings.Contains(d.Reason, "WebFetch") {
		t.Errorf("tool rule: %+v", d)
	}
}

func TestOSFS(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(target, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	var f FileSystem = OSFS{}
	got, err := f.EvalSymlinks(link)
	switch {
	case runtime.GOOS == "windows":
		if err == nil { // links are not resolved on Windows, see docs/reference/platforms.md
			t.Errorf("EvalSymlinks = %q, want an error on Windows", got)
		}
	case err != nil || filepath.Base(got) != "target.txt":
		t.Errorf("EvalSymlinks = %q, %v", got, err)
	}
	if b, err := f.ReadFile(target); err != nil || string(b) != "data" {
		t.Errorf("ReadFile = %q, %v", b, err)
	}
	if _, err := f.ReadFile(filepath.Join(dir, "missing")); err == nil {
		t.Error("ReadFile of a missing file did not fail")
	}
	if _, err := f.EvalSymlinks(filepath.Join(dir, "missing")); err == nil {
		t.Error("EvalSymlinks of a missing file did not fail")
	}
	_ = f.CaseInsensitive()
}

func TestNewWithDefaultsUsesRealFileSystemAndShell(t *testing.T) {
	t.Parallel()
	e, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	if d := e.Evaluate(bash("rm -rf /"), taint.State{}); d.Verdict != Deny {
		t.Errorf("decision = %+v", d)
	}
}

func TestHashSetAndDefaultTrust(t *testing.T) {
	t.Parallel()
	hs := HashSet{"abc": {}}
	if !hs.Pinned("abc") || hs.Pinned("abd") {
		t.Error("HashSet.Pinned is wrong")
	}
}
