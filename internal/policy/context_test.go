package policy

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/ctxfacts"
	"github.com/lukassto/zaslon/internal/taint"
)

const ctxUserRules = `version: 1
rules:
  - id: user.relax-rm
    commands: [rm]
    flags_any: [-r]
    verdict: ask
    reason: "rm -r of {count} files."
    context: {dirty_files: "0"}
    relax_to: allow
    examples: {match: ["rm -r build"], not_match: ["rm build"]}
  - id: user.esc
    commands: [mytool]
    words: [go]
    verdict: allow
    reason: "mytool go on a protected branch ({branch})."
    context: {branch_protected: true, ssh: true}
    escalate_to: ask
    examples: {match: ["mytool go"], not_match: ["mytool stop"]}
`

func ctxEngine(t *testing.T, vals, files map[string]string) (*Engine, *fakeContext) {
	t.Helper()
	fc := &fakeContext{vals: vals}
	opts := Options{FS: &fakeFS{files: files}, Context: fc}
	if files != nil {
		opts.UserPolicy = "/home/u/p.yml"
	}
	return newEngine(t, opts), fc
}

func TestContextRulesNeedNoProbeWhenShapeDoesNotMatch(t *testing.T) {
	t.Parallel()
	e, fc := ctxEngine(t, nil, nil)
	for _, cmd := range []string{"ls -la", "git status", "git push origin feature/x", "rm file.txt", "kubectl get pods", "terraform plan", "echo hi"} {
		e.Evaluate(bash(cmd), taint.State{})
	}
	if n := fc.calls.Load(); n != 0 {
		t.Fatalf("probes ran %d times for commands whose rules need no context", n)
	}
}

func TestProbeRunsOnlyForTheFactsAConditionNeeds(t *testing.T) {
	t.Parallel()
	e, fc := ctxEngine(t, map[string]string{"dirty_files": "0", "branch_protected": "true"}, nil)
	d := e.Evaluate(bash("git push"), taint.State{})
	if d.Verdict != Allow {
		t.Fatalf("clean tree push = %s (%s)", d.Verdict, d.RuleID)
	}
	// branch_protected holds, dirty_files misses: two probes for the one rule
	// that matched the shape, none for the others.
	if n := fc.calls.Load(); n != 2 {
		t.Fatalf("probe calls = %d, want 2", n)
	}
}

func TestProbeAnswersAreSharedBetweenRules(t *testing.T) {
	t.Parallel()
	e, fc := ctxEngine(t, map[string]string{"dirty_files": "2"}, nil)
	e.Evaluate(bash("git reset --hard"), taint.State{})
	if n := fc.calls.Load(); n != 1 {
		t.Fatalf("probe calls = %d, want 1 (one rule asks, the answer is kept)", n)
	}
}

func TestContextVerdictsAndFacts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		cmd  string
		vals map[string]string
		want Verdict
		rule string
	}{
		{"reset dirty", "git reset --hard", map[string]string{"dirty_files": "7"}, Ask, "git.reset-hard-dirty"},
		{"reset clean still asks by the old rule", "git reset --hard", map[string]string{"dirty_files": "0"}, Ask, "git.reset-hard"},
		{"kube prod delete", "kubectl delete pod x", map[string]string{"kube_prod": "true"}, Deny, "cloud.kubectl-delete-prod"},
		{"kube unknown delete", "kubectl delete pod x", map[string]string{"kube_prod": "unknown"}, Deny, "cloud.kubectl-delete-prod"},
		{"kube dev delete", "kubectl delete pod x", map[string]string{"kube_prod": "false"}, Allow, "default.allow"},
		{"terraform prod", "terraform apply", map[string]string{"cloud_prod": "true"}, Ask, "cloud.terraform-prod"},
		{"rm clean", "rm -rf src", map[string]string{"dirty_files": "0"}, Allow, "default.allow"},
		{"worktree force clean", "git worktree remove --force ../wt", map[string]string{"dirty_files": "0"}, Allow, "default.allow"},
		{"worktree force short clean", "git -C /r worktree remove -f wt", map[string]string{"dirty_files": "0"}, Allow, "default.allow"},
		{"worktree force dirty", "git worktree remove --force ../wt", map[string]string{"dirty_files": "3"}, Ask, "git.worktree-remove-force"},
		{"worktree force unknown", "git worktree remove --force ../wt", map[string]string{"dirty_files": "unknown"}, Ask, "git.worktree-remove-force"},
		{"worktree force twice clean", "git worktree remove -f -f ../wt", map[string]string{"dirty_files": "0"}, Ask, "git.worktree-remove-force-twice"},
		{"worktree force cluster clean", "git worktree remove -ff ../wt", map[string]string{"dirty_files": "0"}, Ask, "git.worktree-remove-force-twice"},
		{"worktree long force twice clean", "git worktree remove --force --force ../wt", map[string]string{"dirty_files": "0"}, Ask, "git.worktree-remove-force-twice"},
		{"worktree computed force clean", "git worktree remove --force $WT", map[string]string{"dirty_files": "0"}, Ask, "git.worktree-remove-force-computed"},
		{"worktree plain dirty", "git worktree remove ../wt", map[string]string{"dirty_files": "3"}, Allow, "default.allow"},
		{"rm unknown", "rm -rf src", map[string]string{"dirty_files": "unknown"}, Ask, "filesystem.rm-recursive-dirty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e, _ := ctxEngine(t, tc.vals, nil)
			d := e.Evaluate(bash(tc.cmd), taint.State{})
			if d.Verdict != tc.want || d.RuleID != tc.rule {
				t.Fatalf("got %s %s, want %s %s", d.Verdict, d.RuleID, tc.want, tc.rule)
			}
		})
	}
}

func TestContextReasonCarriesTheCountAndFacts(t *testing.T) {
	t.Parallel()
	e, _ := ctxEngine(t, map[string]string{"dirty_files": "7"}, nil)
	d := e.Explain(bash("git reset --hard"), taint.State{})
	if !strings.Contains(d.Reason, "7 uncommitted") {
		t.Fatalf("reason %q lacks the count", d.Reason)
	}
	if len(d.Facts) != 1 || d.Facts[0].Name != "dirty_files" || d.Facts[0].Value != "7" || !d.Facts[0].Known {
		t.Fatalf("facts = %+v", d.Facts)
	}
}

func TestUnknownFactIsReportedUnknown(t *testing.T) {
	t.Parallel()
	e, _ := ctxEngine(t, map[string]string{"dirty_files": "unknown"}, nil)
	d := e.Evaluate(bash("git reset --hard"), taint.State{})
	if len(d.Facts) != 1 || d.Facts[0].Known || d.Facts[0].Value != "" {
		t.Fatalf("facts = %+v", d.Facts)
	}
}

func TestNoProviderLeavesContextRulesInactive(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	for _, cmd := range []string{"git push origin main", "kubectl delete pod x", "rm -rf src", "terraform apply"} {
		d := e.Evaluate(bash(cmd), taint.State{})
		if strings.Contains(d.RuleID, "prod") || strings.HasSuffix(d.RuleID, "-dirty") || len(d.Facts) != 0 {
			t.Errorf("%s: context rule %s fired without a provider", cmd, d.RuleID)
		}
	}
}

func TestRelaxOnlyOnKnownCleanContext(t *testing.T) {
	t.Parallel()
	files := map[string]string{"/home/u/p.yml": ctxUserRules}
	for _, tc := range []struct {
		dirty string
		want  Verdict
	}{{"0", Allow}, {"3", Ask}, {"unknown", Ask}} {
		e, _ := ctxEngine(t, map[string]string{"dirty_files": tc.dirty}, files)
		d := e.Evaluate(bash("rm -r build"), taint.State{})
		if d.Verdict != tc.want {
			t.Errorf("dirty=%s: %s, want %s (%s)", tc.dirty, d.Verdict, tc.want, d.RuleID)
		}
	}
}

func TestUserEscalationFromAllowNeedsAllConditions(t *testing.T) {
	t.Parallel()
	files := map[string]string{"/home/u/p.yml": ctxUserRules}
	for _, tc := range []struct {
		vals map[string]string
		want Verdict
	}{
		{map[string]string{"branch_protected": "true", "ssh": "true"}, Ask},
		{map[string]string{"branch_protected": "true", "ssh": "false"}, Allow},
		{map[string]string{"branch_protected": "unknown", "ssh": "true"}, Ask},
	} {
		e, _ := ctxEngine(t, tc.vals, files)
		if d := e.Evaluate(bash("mytool go"), taint.State{}); d.Verdict != tc.want {
			t.Errorf("%v: %s, want %s", tc.vals, d.Verdict, tc.want)
		}
	}
}

func TestContextRuleValidation(t *testing.T) {
	t.Parallel()
	for name, rule := range map[string]string{
		"relax of deny":        `{id: user.a, commands: [x], verdict: deny, reason: r, context: {ssh: true}, relax_to: allow}`,
		"relax of locked":      `{id: user.a, commands: [x], verdict: ask, locked: true, reason: r, context: {ssh: true}, relax_to: allow}`,
		"escalate two steps":   `{id: user.a, commands: [x], verdict: allow, reason: r, context: {ssh: true}, escalate_to: deny}`,
		"both":                 `{id: user.a, commands: [x], verdict: ask, reason: r, context: {ssh: true}, escalate_to: deny, relax_to: allow}`,
		"neither":              `{id: user.a, commands: [x], verdict: ask, reason: r, context: {ssh: true}}`,
		"unknown fact":         `{id: user.a, commands: [x], verdict: ask, reason: r, context: {moon: true}, escalate_to: deny}`,
		"bad value":            `{id: user.a, commands: [x], verdict: ask, reason: r, context: {dirty_files: lots}, escalate_to: deny}`,
		"no context map":       `{id: user.a, commands: [x], verdict: ask, reason: r, escalate_to: deny}`,
		"bad scope":            `{id: user.a, commands: [x], verdict: ask, reason: r, context: {ssh: true}, escalate_to: deny, context_scope: moon}`,
		"other kind":           `{id: user.a, kind: pipe_exec, verdict: ask, reason: r, context: {ssh: true}, escalate_to: deny}`,
		"relax of selfprotect": `{id: selfprotect.a, commands: [x], verdict: ask, reason: r, context: {ssh: true}, relax_to: allow}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fs := &fakeFS{files: map[string]string{"/home/u/p.yml": "version: 1\nrules:\n  - " + rule + "\n"}}
			if _, err := New(Options{FS: fs, UserPolicy: "/home/u/p.yml", Shell: testShell(t), Credentials: testCreds(t)}); err == nil {
				t.Fatal("want an error")
			}
		})
	}
}

// blockingContext waits for its context, like a probe that hangs.
type blockingContext struct{ saw chan error }

func (b *blockingContext) Probe(ctx context.Context, _ string, _ ctxfacts.Request, _ ctxfacts.Settings) ctxfacts.Value {
	<-ctx.Done()
	b.saw <- ctx.Err()
	return ctxfacts.Value{}
}

func TestSlowProbeHitsTheBudgetAndLeansStrict(t *testing.T) {
	b := &blockingContext{saw: make(chan error, 1)}
	e := newEngine(t, Options{Context: b, ConfigOverlay: []byte("context:\n  timeout_ms: 5\n")})
	start := time.Now()
	d := e.Evaluate(bash("rm -rf src"), taint.State{})
	if d.Verdict != Ask || d.RuleID != "filesystem.rm-recursive-dirty" {
		t.Fatalf("got %s %s", d.Verdict, d.RuleID)
	}
	if err := <-b.saw; err == nil {
		t.Fatal("probe context was not cancelled")
	}
	if el := time.Since(start); el > 2*time.Second {
		t.Fatalf("evaluation took %s", el)
	}
}

func TestPathsScopeUsesTheWrittenPaths(t *testing.T) {
	t.Parallel()
	e, fc := ctxEngine(t, map[string]string{"dirty_files": "1"}, nil)
	e.Evaluate(bash("rm -rf src ../other"), taint.State{})
	if len(fc.reqs) == 0 || len(fc.reqs[0].Paths) != 2 || fc.reqs[0].Paths[0] != testCwd+"/src" {
		t.Fatalf("requests = %+v", fc.reqs)
	}
	if fc.reqs[0].Dir != testCwd || fc.reqs[0].Home != testHome {
		t.Fatalf("request = %+v", fc.reqs[0])
	}
}

func TestOperandsScopeUsesTheWordsAfterTheRule(t *testing.T) {
	t.Parallel()
	e, fc := ctxEngine(t, map[string]string{"dirty_files": "0"}, nil)
	e.Evaluate(bash("git -C /r/sub worktree remove --force ../wt /abs/wt2"), taint.State{})
	if len(fc.reqs) == 0 || len(fc.reqs[0].Paths) != 2 || fc.reqs[0].Paths[0] != "/r/wt" || fc.reqs[0].Paths[1] != "/abs/wt2" {
		t.Fatalf("requests = %+v", fc.reqs)
	}
}

func TestRelaxIsRefusedForProtectivePacks(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	d := &deps{cfg: e.cfg}
	for _, id := range []string{"selfprotect.x", "selfdisable.x", "canary.x", "failclosed.x", "taint.x"} {
		spec := &RuleSpec{ID: id, Verdict: Ask, Context: map[string]CondValue{"ssh": "true"}, RelaxTo: Allow}
		if _, err := buildGate(spec, d); err == nil {
			t.Errorf("%s: relax_to was accepted", id)
		}
	}
	ok := &RuleSpec{ID: "user.x", Verdict: Ask, Context: map[string]CondValue{"ssh": "true"}, RelaxTo: Allow}
	if _, err := buildGate(ok, d); err != nil {
		t.Errorf("user rule: %v", err)
	}
}

func TestProjectPolicyMayNotRelax(t *testing.T) {
	t.Parallel()
	proj := strings.ReplaceAll(ctxUserRules, "user.", projectPrefix)
	files := map[string]string{"/p/project.yml": proj}
	fc := &fakeContext{vals: map[string]string{"dirty_files": "0"}}
	pin := HashSet{sha256Hex(proj): {}}
	e := newEngine(t, Options{FS: &fakeFS{files: files}, Context: fc, ProjectPolicy: "/p/project.yml", Trust: pin})
	if d := e.Evaluate(bash("rm -r build"), taint.State{}); d.Verdict == Allow && d.RuleID == projectPrefix+"relax-rm" {
		t.Fatal("a project policy relaxed a rule")
	}
	if n := e.Notes(); len(n) != 1 || !strings.Contains(n[0], projectPrefix+"relax-rm") {
		t.Fatalf("notes = %q, want one about the ignored relax rule", n)
	}
}

// A provider that reports a clean, non-production context must change no
// verdict of the benign corpus, and it is asked only by commands that name a
// context rule's command.
func TestBenignCorpusIsUnchangedByACleanContext(t *testing.T) {
	t.Parallel()
	plain := newEngine(t, Options{})
	fc := &fakeContext{}
	withCtx := newEngine(t, Options{Context: fc})
	asked := 0
	for _, e := range readCorpus(t, "benign.jsonl") {
		before := fc.calls.Load()
		a := plain.Evaluate(e.call(), e.state())
		b := withCtx.Evaluate(e.call(), e.state())
		if a.Verdict != b.Verdict || a.RuleID != b.RuleID {
			t.Errorf("%s %q: %s by %s became %s by %s", e.ID, e.Command, a.Verdict, a.RuleID, b.Verdict, b.RuleID)
		}
		if fc.calls.Load() != before {
			asked++
			if !namesContextCommand(e.Command) {
				t.Errorf("%q started a probe", e.Command)
			}
		}
	}
	t.Logf("%d benign commands needed a probe", asked)
}

func namesContextCommand(cmd string) bool {
	for _, w := range []string{"git", "kubectl", "oc", "rm", "terraform", "tofu", "terragrunt"} {
		if strings.Contains(cmd, w) {
			return true
		}
	}
	return false
}
