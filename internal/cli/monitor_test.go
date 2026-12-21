package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// monitorJudge answers every call with the given verdict and rule.
func monitorJudge(h *harness, v policy.Verdict, rule string) {
	h.judge.decide = func(policy.Call, taint.State) policy.Decision {
		return policy.Decision{Verdict: v, RuleID: rule, Reason: "because"}
	}
}

func TestHookMonitorModeAnswersAllowAndAudits(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.setConfig("mode: monitor\n")
	monitorJudge(h, policy.Ask, "fs.rm")
	h.stdin(pre("rm -rf x"))
	if code := h.run("hook", "pre"); code != 0 {
		t.Fatalf("exit %d, stderr %s", code, h.errb)
	}
	if h.out.Len() != 0 {
		t.Errorf("a monitored call printed %q", h.out)
	}
	raw := readFile(t, filepath.Join(h.root, "state", "audit.jsonl"))
	if !strings.Contains(raw, `"monitored":true`) || !strings.Contains(raw, `"verdict":"ask"`) || !strings.Contains(raw, `"rule":"fs.rm"`) {
		t.Errorf("audit entry = %s", raw)
	}
}

func TestHookMonitorModeKeepsSelfProtection(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.setConfig("mode: monitor\n")
	monitorJudge(h, policy.Deny, "selfprotect.zaslon-cli")
	h.stdin(pre("zaslon trust x"))
	h.run("hook", "pre")
	if dec, _ := permission(t, h.out.String()); dec != "deny" {
		t.Errorf("decision = %q, self-protection must stay enforced", dec)
	}
}

func TestHookMonitorRuleListObservesOnlyThoseRules(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	for rule, want := range map[string]string{"git.force-push": "", "fs.rm": "ask"} {
		h := newHarness(t)
		h.setConfig("monitor_rules: [git.*]\n")
		monitorJudge(h, policy.Ask, rule)
		h.stdin(pre("x"))
		h.run("hook", "pre")
		if want == "" {
			if h.out.Len() != 0 {
				t.Errorf("%s: printed %q, want a silent allow", rule, h.out)
			}
			continue
		}
		if dec, _ := permission(t, h.out.String()); dec != want {
			t.Errorf("%s: decision %q, want %q", rule, dec, want)
		}
	}
}

// hookDecision runs one hook call and returns the decision, "" for no answer.
func hookDecision(t *testing.T, h *harness) string {
	t.Helper()
	h.stdin(pre("rm x"))
	h.run("hook", "pre")
	if h.out.Len() == 0 {
		return ""
	}
	dec, _ := permission(t, h.out.String())
	return dec
}

func TestManagedLockBeatsEveryLowerMonitorSetting(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.setConfig("mode: monitor\nmonitor_rules: [fs.rm]\n")
	h.judge.monitor = []string{"fs.rm"}
	h.setManaged("mode: enforce\nlock: true\n")
	monitorJudge(h, policy.Ask, "fs.rm")
	if dec := hookDecision(t, h); dec != "ask" {
		t.Errorf("decision = %q, a locked managed enforce must win", dec)
	}
}

func TestManagedEnforceWithoutLockBeatsOnlyTheMode(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.setConfig("mode: monitor\n")
	h.setManaged("mode: enforce\n")
	monitorJudge(h, policy.Ask, "fs.rm")
	if dec := hookDecision(t, h); dec != "ask" {
		t.Errorf("decision = %q, the user file must not weaken a managed mode", dec)
	}
	h = newHarness(t)
	h.setConfig("monitor_rules: [fs.rm]\n")
	h.setManaged("mode: enforce\n")
	monitorJudge(h, policy.Ask, "fs.rm")
	if dec := hookDecision(t, h); dec != "" {
		t.Errorf("decision = %q, without lock the lower rule list still applies", dec)
	}
}

func TestManagedLockKeepsItsOwnMonitorSettings(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.setManaged("mode: monitor\nlock: true\n")
	h.setConfig("mode: enforce\n")
	monitorJudge(h, policy.Ask, "fs.rm")
	if dec := hookDecision(t, h); dec != "" {
		t.Errorf("decision = %q, the managed monitor mode must observe", dec)
	}
}

func TestManagedFileWinsOverTheEnvironmentOfCommands(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.vars["ZASLON_PRESET"] = "guardrails"
	h.setManaged("preset: strict\n")
	if got := readConfigValue(t, h, "preset"); got != "strict" {
		t.Errorf("preset = %q, the managed file outranks the environment", got)
	}
}

func TestUserFileCannotLock(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.setConfig("lock: true\n")
	monitorJudge(h, policy.Ask, "fs.rm")
	if dec := hookDecision(t, h); dec != "ask" {
		t.Errorf("decision = %q, a config that does not load must fail closed", dec)
	}
	h.mustContain("stderr", h.errb.String(), "lock")
}

func TestBrokenManagedFileFailsClosed(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.setManaged("mode: [not, valid\n")
	if dec := hookDecision(t, h); dec != "ask" {
		t.Errorf("decision = %q, a managed file that does not load must fail closed", dec)
	}
}

// A monitored verdict says nothing, with or without emit_allow: an explicit
// allow would skip the host's own permission prompt.
func TestMonitoredVerdictIgnoresEmitAllow(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	for _, emit := range []string{"false", "true"} {
		h := newHarness(t)
		h.setConfig("mode: monitor\nhook:\n  emit_allow: " + emit + "\n")
		monitorJudge(h, policy.Ask, "fs.rm")
		if dec := hookDecision(t, h); dec != "" || h.out.Len() != 0 {
			t.Errorf("emit_allow %s: answered %q, want no output", emit, h.out)
		}
	}
	h := newHarness(t)
	h.setConfig("hook:\n  emit_allow: true\n")
	h.stdin(pre("ls"))
	h.run("hook", "pre")
	if dec, _ := permission(t, h.out.String()); dec != "allow" {
		t.Errorf("an enforced allow with emit_allow = %q, want an explicit allow", dec)
	}
}

func TestDoctorManagedCheck(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX permission bits")
	}
	h := newHarness(t)
	d := doctorCmd{shared: shared{Env: h.env}}
	if got := d.managedChecks(); len(got) != 0 {
		t.Fatalf("no managed file, yet %d checks", len(got))
	}
	path := filepath.Join(h.root, "managed", "zaslon-managed.yml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	h.env.Platform.ManagedConfig = path
	h.fs.files[path] = []byte("mode: enforce\nlock: true\n")
	for _, tt := range []struct {
		mode   os.FileMode
		status doctor.Status
		want   string
	}{{0o644, doctor.OK, "lock is true"}, {0o666, doctor.Warn, "writable by every user"}} {
		if err := os.WriteFile(path, nil, tt.mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, tt.mode); err != nil {
			t.Fatal(err)
		}
		d = doctorCmd{shared: shared{Env: h.env}}
		checks := d.managedChecks()
		if len(checks) != 1 {
			t.Fatalf("checks = %d", len(checks))
		}
		if r := checks[0].Run(t.Context()); r.Status != tt.status || !strings.Contains(r.Detail, tt.want) {
			t.Errorf("mode %o: %+v", tt.mode, r)
		}
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	h.fs.files[path] = []byte("mode: [broken\n")
	d = doctorCmd{shared: shared{Env: h.env}}
	if r := d.managedChecks()[0].Run(t.Context()); r.Status != doctor.Warn || !strings.Contains(r.Detail, "cannot be read") {
		t.Errorf("broken file: %+v", r)
	}
}

func TestHookEnforceInTheFileDoesNotForce(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.setConfig("mode: enforce\nmonitor_rules: [fs.rm]\n")
	monitorJudge(h, policy.Ask, "fs.rm")
	h.stdin(pre("rm x"))
	h.run("hook", "pre")
	if h.out.Len() != 0 {
		t.Errorf("the listed rule was enforced: %q", h.out)
	}
}

func TestConfigSetModeMonitor(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	if code := h.run("config", "set", "mode", "monitor"); code != 0 {
		t.Fatalf("exit %d, stderr %s", code, h.errb)
	}
	if got := readConfigValue(t, h, "mode"); got != "monitor" {
		t.Errorf("mode = %q", got)
	}
	h2 := newHarness(t)
	if code := h2.run("config", "set", "mode", "observe"); code == 0 {
		t.Error("an unknown mode was accepted")
	}
}

func readConfigValue(t *testing.T, h *harness, key string) string {
	t.Helper()
	h.out.Reset()
	if code := h.run("config", "get", key); code != 0 {
		t.Fatalf("config get: %d %s", code, h.errb)
	}
	return strings.TrimSpace(h.out.String())
}

func TestDoctorMonitorCheck(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	d := doctorCmd{shared: shared{Env: h.env}}
	res, err := d.resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.monitorChecks(res); len(got) != 0 {
		t.Fatalf("enforce mode, yet %d checks", len(got))
	}
	h.setConfig("mode: monitor\n")
	if res, err = d.resolve(nil); err != nil {
		t.Fatal(err)
	}
	checks := d.monitorChecks(res)
	if len(checks) != 1 {
		t.Fatalf("checks = %d", len(checks))
	}
	if r := checks[0].Run(t.Context()); r.Status != doctor.Warn || r.Fix == "" {
		t.Errorf("monitor mode: %+v", r)
	}
	h.setConfig("monitor_rules: [git.*]\n")
	if res, err = d.resolve(nil); err != nil {
		t.Fatal(err)
	}
	checks = d.monitorChecks(res)
	if len(checks) != 1 {
		t.Fatalf("rule list: checks = %d", len(checks))
	}
	if r := checks[0].Run(t.Context()); r.Status != doctor.Warn || !strings.Contains(r.Detail, "git.*") {
		t.Errorf("rule list: %+v", r)
	}
}

func TestMonitorReportAndAuditVerify(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.setConfig("mode: monitor\n")
	for _, c := range []struct {
		v    policy.Verdict
		rule string
	}{{policy.Ask, "fs.rm"}, {policy.Ask, "fs.rm"}, {policy.Deny, "git.force-push"}} {
		monitorJudge(h, c.v, c.rule)
		h.stdin(pre("x"))
		h.run("hook", "pre")
	}
	h.out.Reset()
	if code := h.run("monitor", "report"); code != 0 {
		t.Fatalf("exit %d, stderr %s", code, h.errb)
	}
	want := "fs.rm: would ask 2, would deny 0\ngit.force-push: would ask 0, would deny 1\n"
	if got := h.out.String(); !strings.Contains(got, want) || !strings.Contains(got, "total: 2 rule(s), would ask 2, would deny 1") {
		t.Errorf("report = %q", got)
	}
	h.out.Reset()
	h.run("audit", "verify")
	if !strings.Contains(h.out.String(), "monitored: 3 entries") {
		t.Errorf("audit verify = %q", h.out)
	}
}

func TestMonitorReportEmptyAndUsage(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.setConfig("mode: monitor\n")
	monitorJudge(h, policy.Allow, "default.allow")
	h.stdin(pre("ls"))
	h.run("hook", "pre")
	h.out.Reset()
	if code := h.run("monitor", "report"); code != 0 || !strings.Contains(h.out.String(), "No monitored calls") {
		t.Errorf("exit %d, out %q", code, h.out)
	}
	if code := newHarness(t).run("monitor"); code != ExitUsage {
		t.Errorf("no subcommand: exit %d", code)
	}
	if code := newHarness(t).run("monitor", "report", "--file", "/nonexistent/x.jsonl"); code != ExitFail {
		t.Errorf("missing file: exit %d", code)
	}
}
