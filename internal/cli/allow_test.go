package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

const testRule = "git.force-push"

// asking makes the fake engine ask for the force push and allow the rest.
func (h *harness) asking() {
	h.judge.decide = func(c policy.Call, _ taint.State) policy.Decision {
		if strings.Contains(c.Command, "--force") {
			return policy.Decision{Verdict: policy.Ask, RuleID: testRule}
		}
		if strings.Contains(c.Command, "id_rsa") {
			return policy.Decision{Verdict: policy.Ask, RuleID: "selfprotect.guard-files"}
		}
		return policy.Decision{Verdict: policy.Allow}
	}
}

func (h *harness) approvalsFile() string { return h.root + "/state/approvals.json" }

func TestAllowCreatesAnApprovalAfterConfirmation(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.asking()
	if code := h.run("allow", "--command", "git push --force origin main", "--expires", "30m"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "scope:   rule "+testRule, "Bash git push --force origin <arg>", "expires: in 30m0s", "created")
	file := string(h.fs.files[h.approvalsFile()])
	h.mustContain("approvals file", file, `"value": "git.force-push"`, "Bash git push --force origin <arg>", h.env.Platform.Cwd)
	h.mustNotContain("approvals file", file, "origin main")

	h.run("allow", "list")
	h.mustContain("list", h.out.String(), testRule, "Bash git push --force origin <arg>")
}

func TestAllowRefusals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		args  []string
		setup func(*harness)
		want  int
		err   string
	}{
		{"agent session", []string{"allow", "--command", "git push --force x"}, func(h *harness) { h.vars["CLAUDECODE"] = "1" }, ExitFail, "agent"},
		{"no terminal", []string{"allow", "--command", "git push --force x"}, func(h *harness) { h.env.Tty = nil }, ExitFail, "terminal"},
		{"person says no", []string{"allow", "--command", "git push --force x"}, func(h *harness) {
			h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("n\n")), nil }
		}, ExitFail, "not confirmed"},
		{"not an ask", []string{"allow", "--command", "ls"}, nil, ExitFail, "only lowers an ask"},
		{"guard rule", []string{"allow", "--command", "cat id_rsa"}, nil, ExitFail, "guard rule"},
		{"wrong rule", []string{"allow", "--rule", "git.other", "--command", "git push --force x"}, nil, ExitFail, "not git.other"},
		{"guard rule by name", []string{"allow", "--rule", "selfprotect.x", "--shape", "Bash x"}, nil, ExitFail, "guard rule"},
		{"no shape for a pipeline", []string{"allow", "--command", "git push --force x | cat"}, nil, ExitFail, "no shape"},
		{"too long", []string{"allow", "--command", "git push --force x", "--expires", "72h"}, nil, ExitFail, "outside"},
		{"both command and shape", []string{"allow", "--command", "x", "--shape", "y"}, nil, ExitUsage, "usage"},
		{"neither", []string{"allow"}, nil, ExitUsage, "usage"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.asking()
			if tt.setup != nil {
				tt.setup(h)
			}
			if code := h.run(tt.args...); code != tt.want {
				t.Fatalf("exit %d, want %d: %s", code, tt.want, h.errb)
			}
			h.mustContain("stderr", h.errb.String(), tt.err)
			if _, ok := h.fs.files[h.approvalsFile()]; ok {
				t.Error("an approval was written")
			}
		})
	}
}

func TestAllowExtendRevokePrune(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.asking()
	h.run("allow", "--command", "git push --force origin main")
	m := regexp.MustCompile(`approval (\w{8}) created`).FindStringSubmatch(h.out.String())
	if m == nil {
		t.Fatalf("no id in %q", h.out)
	}
	id := m[1]
	if code := h.run("allow", "extend", id, "--expires", "3h"); code != ExitOK {
		t.Fatalf("extend: %d %s", code, h.errb)
	}
	h.mustContain("extend", h.out.String(), "now expires 2026-12-01T15:00:00Z")
	h.vars["CLAUDECODE"] = "1"
	if code := h.run("allow", "extend", id); code != ExitFail {
		t.Errorf("extend in an agent session: %d", code)
	}
	if code := h.run("allow", "revoke", id); code != ExitOK {
		t.Errorf("an agent may revoke: %d %s", code, h.errb)
	}
	if code := h.run("allow", "revoke", id); code != ExitFail {
		t.Errorf("second revoke: %d", code)
	}
	h.run("allow", "prune")
	h.mustContain("prune", h.out.String(), "0 expired")
}

func TestAllowListHidesExpiredUnlessAsked(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.asking()
	h.run("allow", "--command", "git push --force origin main", "--expires", "1m")
	h.env.Now = func() time.Time { return time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC) }
	h.run("allow", "list")
	h.mustContain("list", h.out.String(), "no active approvals")
	h.run("allow", "list", "--all")
	h.mustContain("list --all", h.out.String(), "expired", testRule)
	h.run("allow", "prune")
	h.mustContain("prune", h.out.String(), "1 expired")
}

func TestAllowListShowsTheProbation(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.asking()
	h.run("allow", "--command", "git push --force origin main", "--expires", "1h")
	id := regexp.MustCompile(`approval (\w+) created`).FindStringSubmatch(h.out.String())[1]
	log := filepath.Join(h.root, "state", "probation.jsonl")
	line := func(extra string) []byte {
		return []byte(`{"v":1,"kind":"call","approval":"` + id + `","verdict":"ask"` + extra + "}\n")
	}
	h.fs.files[log] = append(line(""), line(`,"signals":["new_host"]`)...)
	h.run("allow", "list")
	h.mustContain("watching", h.out.String(), "probation: watching, 2 of 20 calls", "1 soft")

	h.fs.files[log] = append(h.fs.files[log], []byte(`{"v":1,"kind":"suspend","approval":"`+id+`","signal":"new_remote"}`+"\n")...)
	h.run("allow", "list")
	h.mustContain("suspended", h.out.String(), "probation: suspended", "git remote")

	h.fs.files[log] = append(h.fs.files[log], []byte(`{"v":1,"kind":"call","approval":"gone0000"}`+"\n")...)
	h.run("allow", "prune")
	h.mustNotContain("prune", string(h.fs.files[log]), "gone0000")
	h.mustContain("prune", string(h.fs.files[log]), id)
}

// --- learn ---

type fixedClock time.Time

func (c fixedClock) Now() time.Time { return time.Time(c) }

// writeAudit writes a real, hash-chained log with the given entries at the
// given times.
func writeAudit(t *testing.T, path string, entries []audit.Entry, times []time.Time) {
	t.Helper()
	cfg, err := audit.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	deps := audit.SystemDeps(cfg)
	for i, e := range entries {
		deps.Clock = fixedClock(times[i])
		l, err := audit.New(path, cfg, deps)
		if err != nil {
			t.Fatal(err)
		}
		if err := l.Append(e); err != nil {
			t.Fatal(err)
		}
	}
}

// askAndRun appends an ask and its run for each time.
func askAndRun(t *testing.T, path, shape string, tainted bool, at ...time.Time) {
	t.Helper()
	askAndRunRule(t, path, testRule, shape, tainted, at...)
}

// askAndRunRule is askAndRun for the ask of another rule.
func askAndRunRule(t *testing.T, path, rule, shape string, tainted bool, at ...time.Time) {
	t.Helper()
	es := make([]audit.Entry, 0, 2*len(at))
	ts := make([]time.Time, 0, 2*len(at))
	for i, when := range at {
		id := fmt.Sprintf("tu-%d-%d", when.Unix(), i)
		es = append(es,
			audit.Entry{Event: "pre", Session: "s", Verdict: "ask", Rule: rule, ToolUse: id, Project: "/work/proj", Shape: shape, Tainted: tainted},
			audit.Entry{Event: "post", Session: "s", ToolUse: id, Reason: "ran"})
		ts = append(ts, when, when.Add(time.Second))
	}
	writeAudit(t, path, es, ts)
}

func (h *harness) auditPath() string { return filepath.Join(h.root, "state", "audit.jsonl") }

func daysBefore(n int) []time.Time {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	var out []time.Time
	for i := 1; i <= n; i++ {
		out = append(out, now.AddDate(0, 0, -i))
	}
	return out
}

const learnShape = "Bash git push --force origin <arg>"

func TestLearnSuggestsAndAppliesOnlyOnConfirmation(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	askAndRun(t, h.auditPath(), learnShape, false, daysBefore(3)...)
	if code := h.run("learn", "--suggest"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	out := h.out.String()
	h.mustContain("suggest", out, testRule, "ran 3 times on 3 different days", "exactly this rule, this shape and this project", "zaslon learn --apply ")
	if _, ok := h.fs.files[h.approvalsFile()]; ok {
		t.Fatal("--suggest wrote a file")
	}
	id := strings.Fields(out)[0]

	h.vars["CLAUDECODE"] = "1"
	if code := h.run("learn", "--apply", id); code != ExitFail {
		t.Errorf("apply in an agent session: %d", code)
	}
	delete(h.vars, "CLAUDECODE")
	h.env.Tty = nil
	if code := h.run("learn", "--apply", id); code != ExitFail {
		t.Errorf("apply without a terminal: %d", code)
	}
	if _, ok := h.fs.files[h.approvalsFile()]; ok {
		t.Fatal("an approval exists before any confirmation")
	}
	h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("y\n")), nil }
	if code := h.run("learn", "--apply", id); code != ExitOK {
		t.Fatalf("apply: %d %s", code, h.errb)
	}
	h.mustContain("approvals file", string(h.fs.files[h.approvalsFile()]), `"path": "/work/proj"`, learnShape)
	if code := h.run("learn", "--apply", "nope"); code != ExitFail {
		t.Errorf("unknown id: %d", code)
	}
}

func TestLearnPoisoningAndGuardCases(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC)
	same := []time.Time{}
	for i := 0; i < 30; i++ {
		same = append(same, now.Add(-time.Duration(i)*time.Minute))
	}
	tests := []struct {
		name  string
		write func(*testing.T, string)
		want  string
	}{
		{"one day is not a routine", func(t *testing.T, p string) { t.Helper(); askAndRun(t, p, learnShape, false, same...) }, "different days"},
		{"tainted session", func(t *testing.T, p string) { t.Helper(); askAndRun(t, p, learnShape, true, daysBefore(4)...) }, "untrusted content"},
		{"too few", func(t *testing.T, p string) { t.Helper(); askAndRun(t, p, learnShape, false, daysBefore(2)...) }, "fewer than 3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			tt.write(t, h.auditPath())
			h.run("learn")
			h.mustContain("stdout", h.out.String(), "no suggestions", "held back", tt.want)
			h.mustNotContain("stdout", h.out.String(), "--apply")
		})
	}
}

func TestLearnNeedsALog(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	if code := h.run("learn"); code != ExitFail {
		t.Errorf("exit %d", code)
	}
}

// --- improve ---

func TestImproveShowsTheReportAndOpensOnlyAfterConfirmation(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	askAndRun(t, h.auditPath(), "Bash aws s3 sync <path> <url:acme.example.com>", false, daysBefore(6)...)
	var opened []string
	h.env.OpenURL = func(u string) error { opened = append(opened, u); return nil }
	if code := h.run("improve", "--dry-run"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	out := h.out.String()
	h.mustContain("preview", out, "Nothing has been sent", "Rule: "+testRule, "6 runs on 6 days", "Bash aws s3 sync <path> <url>", "https://github.com/lukassto/zaslon/issues/new?")
	h.mustNotContain("preview", out, "acme.example.com")
	if len(opened) != 0 {
		t.Fatal("the browser was opened by a dry run")
	}

	h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("n\n")), nil }
	if code := h.run("improve", "--open"); code != ExitFail || len(opened) != 0 {
		t.Errorf("declined: exit %d, opened %v", code, opened)
	}
	h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("y\n")), nil }
	if code := h.run("improve", "--open"); code != ExitOK || len(opened) != 1 || !strings.HasPrefix(opened[0], "https://") {
		t.Errorf("confirmed: exit %d, opened %v", code, opened)
	}
	h.vars["CLAUDECODE"] = "1"
	if code := h.run("improve", "--open"); code != ExitFail || len(opened) != 1 {
		t.Errorf("agent session: exit %d, opened %v", code, opened)
	}
	if code := h.run("improve", "--open", "--dry-run"); code != ExitUsage {
		t.Errorf("--open with --dry-run: %d", code)
	}
}

func TestImproveSkipsKnownAndTooFew(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	askAndRun(t, h.auditPath(), learnShape, false, daysBefore(2)...)
	h.run("improve")
	h.mustContain("stdout", h.out.String(), "nothing is worth reporting")
}

func TestImproveMissed(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.asking()
	if code := h.run("improve", "--missed", "mytool frobnicate /home/lukas/secret-project/build --everything"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "Bash mytool frobnicate <path> --everything", "Verdict: allow", "Missed")
	h.mustNotContain("stdout", h.out.String(), "secret-project", "/home/lukas")
	h.run("improve", "--missed", "git push --force origin main")
	h.mustContain("already stopped", h.out.String(), "already asks about or denies")
	h.run("improve", "--missed", "ls | sh")
	h.mustContain("no shape", h.out.String(), "cannot be reduced")
}

// --- init --skill ---

func TestInitSkill(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a Linux platform, whose mode bit checks fail on NTFS")
	}
	skill := "---\nname: zaslon-learn\n---\nbody\n"
	h := newHarness(t)
	h.env.Skills = fstest.MapFS{"zaslon-learn/SKILL.md": {Data: []byte(skill)}}
	h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("n\n")), nil }
	target := filepath.Join(h.env.Platform.Home, ".claude", "skills", "zaslon-learn", "SKILL.md")
	if code := h.run("init", "--yes", "--skill"); code != ExitOK {
		t.Fatalf("init --yes does not need the question: %d %s", code, h.errb)
	}
	if got := string(h.fs.files[target]); got != skill {
		t.Errorf("skill = %q", got)
	}
	h.run("init", "--yes", "--skill")
	h.mustContain("second run", h.out.String(), "up to date")

	h = newHarness(t)
	h.env.Skills = fstest.MapFS{"zaslon-learn/SKILL.md": {Data: []byte(skill)}}
	h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("n\n")), nil }
	if code := h.run("init", "--yes", "--skill", "--dry-run"); code != ExitOK {
		t.Fatalf("dry run: %d", code)
	}
	if _, ok := h.fs.files[target]; ok {
		t.Error("dry run wrote the skill")
	}
}

// TestLearnAllowExactSnippets: the allow-exact format prints a rule the user
// policy accepts for a literal shape, names the shape with a placeholder in a
// comment, and says that a run after an ask is no proof of approval.
func TestLearnAllowExactSnippets(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	askAndRun(t, h.auditPath(), "Bash git reset --hard", false, daysBefore(3)...)
	if code := h.run("learn", "--suggest", "--format", "allow-exact"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	out := h.out.String()
	h.mustContain("snippet", out, `exact: ["git", "reset", "--hard"]`, "verdict: allow", "every project", "auto-approves", "expires:")

	policyFile := filepath.Join(t.TempDir(), "policy.yml")
	if err := os.WriteFile(policyFile, []byte("version: 1\nrules:\n"+out), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := policy.New(policy.Options{FS: policy.OSFS{}, UserPolicy: policyFile}); err != nil {
		t.Fatalf("the user policy does not accept the snippet: %v\n%s", err, out)
	}

	h2 := newHarness(t)
	askAndRun(t, h2.auditPath(), learnShape, false, daysBefore(3)...)
	if code := h2.run("learn", "--suggest", "--format", "allow-exact"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h2.errb)
	}
	h2.mustContain("skipped", h2.out.String(), "no allow_exact form", "zaslon learn --apply")
	h2.mustNotContain("skipped", h2.out.String(), "exact: [")
	if code := h2.run("learn", "--suggest", "--format", "xml"); code != ExitFail {
		t.Errorf("bad format exit %d", code)
	}
	h2.out.Reset()
	if code := h2.run("learn", "--suggest"); code != ExitOK {
		t.Fatal(code)
	}
	h2.mustContain("text footer", h2.out.String(), "automatically")
}
