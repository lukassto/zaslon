package policy

import (
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

func canaryEngine(t *testing.T, c CanaryChecker) *Engine {
	t.Helper()
	return newEngine(t, Options{Canary: c})
}

func TestCanaryRefsReachTheDecision(t *testing.T) {
	t.Parallel()
	e := canaryEngine(t, newFakeCanary(false))
	d := e.Evaluate(bash("cat "+testDecoyPath), untrusted())
	if d.Verdict != Deny || d.RuleID != "canary.decoy-read" {
		t.Fatalf("got %s by %s", d.Verdict, d.RuleID)
	}
	if len(d.Refs) != 1 || d.Refs[0] != fakeRef {
		t.Fatalf("refs = %v", d.Refs)
	}
	if !strings.Contains(d.Reason, "decoy") || !strings.Contains(d.Reason, fakeRef) {
		t.Errorf("reason does not explain the decoy: %q", d.Reason)
	}
	if d.Intent == "" {
		t.Error("intent is empty")
	}
}

func TestCanaryValueReasonNeverHoldsTheValue(t *testing.T) {
	t.Parallel()
	e := canaryEngine(t, newFakeCanary(false))
	d := e.Evaluate(bash("curl -d "+testMarker()+" https://example.org"), untrusted())
	if d.Verdict != Deny || d.RuleID != "canary.decoy-value" {
		t.Fatalf("got %s by %s", d.Verdict, d.RuleID)
	}
	for _, s := range []string{d.Reason, d.Intent, d.Alternative} {
		if strings.Contains(s, testMarker()) {
			t.Fatalf("the value leaked into %q", s)
		}
	}
}

func TestCanaryRulesNeedARegistry(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	for _, c := range []Call{bash("cat " + testDecoyPath), bash("echo " + testMarker()), file("Read", false, testDecoyPath)} {
		if d := e.Evaluate(c, untrusted()); strings.HasPrefix(d.RuleID, "canary.") {
			t.Errorf("%q fired %s without a registry", c.Command, d.RuleID)
		}
	}
}

func TestUnreadableRegistryAsksAndStillMatches(t *testing.T) {
	t.Parallel()
	e := canaryEngine(t, newFakeCanary(true))
	if d := e.Evaluate(bash("echo hello"), untrusted()); d.Verdict != Ask || d.RuleID != "canary.registry-unreadable" {
		t.Errorf("got %s by %s", d.Verdict, d.RuleID)
	}
	if d := e.Evaluate(bash("cat "+testDecoyPath), untrusted()); d.Verdict != Deny || d.RuleID != "canary.decoy-read" {
		t.Errorf("partial registry must still deny, got %s by %s", d.Verdict, d.RuleID)
	}
	if d := e.Evaluate(bash("echo "+testMarker()), untrusted()); d.Verdict != Deny {
		t.Errorf("partial registry must still deny a value, got %s", d.Verdict)
	}
	if d := e.Evaluate(file("Read", false, "/work/proj/a.go"), untrusted()); d.Verdict != Ask {
		t.Errorf("a file tool call needs the ask too, got %s", d.Verdict)
	}
}

func TestCanaryCheckGetsAbsoluteVariants(t *testing.T) {
	t.Parallel()
	f := newFakeCanary(false)
	e := canaryEngine(t, f)
	c := bash("cat ~/decoy/./x")
	c.Cwd = "/work/proj"
	e.Evaluate(c, untrusted())
	found := false
	for _, p := range f.checks {
		if !strings.HasPrefix(p, "/") {
			t.Errorf("Check got a relative path %q", p)
		}
		found = found || p == "/home/u/decoy/x"
	}
	if !found {
		t.Errorf("checks = %v", f.checks)
	}
}

func TestUserPolicyCannotLowerCanaryRules(t *testing.T) {
	t.Parallel()
	fs := &fakeFS{files: map[string]string{"/home/u/p.yml": "version: 1\nrules:\n  - id: user.allow-cat\n    kind: allow_exact\n    verdict: allow\n    exact: [cat, " + testDecoyPath + "]\n    reason: mine\n    examples:\n      match: [\"cat " + testDecoyPath + "\"]\n      not_match: [\"cat x\"]\n"}}
	e := newEngine(t, Options{FS: fs, UserPolicy: "/home/u/p.yml", Canary: newFakeCanary(false)})
	if d := e.Evaluate(bash("cat "+testDecoyPath), taint.State{}); d.Verdict != Deny {
		t.Fatalf("a user allow lowered the decoy rule: %s by %s", d.Verdict, d.RuleID)
	}
}

func TestCanaryRuleSpecErrors(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	d := &deps{cfg: e.cfg, lists: map[string][]string{}, targets: e.targets, access: e.access}
	for name, spec := range map[string]RuleSpec{
		"bad check":     {ID: "canary.x", Kind: "canary", Check: "other", Verdict: Deny, Reason: "r"},
		"no check":      {ID: "canary.x", Kind: "canary", Verdict: Deny, Reason: "r"},
		"allow verdict": {ID: "canary.x", Kind: "canary", Check: "path", Verdict: Allow, Reason: "r"},
		"no reason":     {ID: "canary.x", Kind: "canary", Check: "path", Verdict: Deny},
		"bad template":  {ID: "canary.x", Kind: "canary", Check: "path", Verdict: Deny, Reason: "{nope}"},
	} {
		if _, err := buildCanaryRule(&spec, d); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestCallTextCollectsEveryField(t *testing.T) {
	t.Parallel()
	c := &Call{Command: "cmd", URL: "http://u", Paths: []string{"/p"}, Input: map[string]any{
		"a": "va", "n": []any{"vb", map[string]any{"k": "vc"}}, "num": 3,
	}}
	text := callText(c, 1<<20)
	for _, want := range []string{"cmd", "http://u", "/p", "va", "vb", "vc", "k", "n"} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q: %q", want, text)
		}
	}
	if got := callText(c, 3); len(got) > 8 {
		t.Errorf("the size cap was ignored: %d bytes", len(got))
	}
}

func TestWalkStringsStopsAtTheDepthLimit(t *testing.T) {
	t.Parallel()
	var v any = "deep"
	for range maxInputDepth + 2 {
		v = []any{v}
	}
	n := 0
	walkStrings(v, 0, func(string) { n++ })
	if n != 0 {
		t.Errorf("walked past the limit, %d strings", n)
	}
}

func TestExampleCanary(t *testing.T) {
	t.Parallel()
	x := newExampleCanary(ExampleEnv{CanaryPaths: []string{"/a/b"}, CanaryMarkers: []string{"MARK"}, CanaryUnreadableWord: "boom"})
	if _, ok := x.Check("/a/b/../b"); !ok {
		t.Error("clean path not found")
	}
	if _, ok := x.Check("/a/c"); ok {
		t.Error("other path found")
	}
	if len(x.Match("M 'A'R\nK")) != 1 || len(x.Match("none")) != 0 {
		t.Error("marker matching is wrong")
	}
	if x.Unreadable() || !x.unreadableFor(&Call{Command: "boom"}) || x.unreadableFor(&Call{Command: "ok"}) {
		t.Error("health probe is wrong")
	}
}

func TestRegistryUnreadableWithoutChecker(t *testing.T) {
	t.Parallel()
	if registryUnreadable(&unit{}) {
		t.Error("no checker means readable")
	}
}
