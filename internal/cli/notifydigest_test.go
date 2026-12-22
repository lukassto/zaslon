package cli

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/fakesecret"
)

const digestHookSettings = `version: 1
channels:
  phone:
    type: webhook
    enabled: true
    url: {file: %s}
    digest: {enabled: true, weekday: mon, hour: 8}
`

// seedDigestLog writes a week of entries whose text fields hold content that a
// digest must never show.
func (h *notifyHarness) seedDigestLog(canary string) {
	h.t.Helper()
	now := h.env.Now()
	var es []audit.Entry
	var ts []time.Time
	add := func(ago time.Duration, verdict, rule string) {
		es = append(es, audit.Entry{
			Event: "pre", Session: "s", Tool: "Bash", Verdict: verdict, Rule: rule,
			Preview: "curl " + canary, Shape: "rm -rf /home/" + canary, Project: "/home/me/" + canary,
		})
		ts = append(ts, now.Add(-ago))
	}
	for range 4 {
		add(time.Hour, "allow", "")
	}
	add(2*time.Hour, "ask", "bash.rm")
	add(3*time.Hour, "ask", "bash.rm")
	add(4*time.Hour, "deny", "net.curl")
	add(9*24*time.Hour, "ask", "bash.rm")
	writeAudit(h.t, h.auditPath(), es, ts)
}

func (h *notifyHarness) digestSettings() string {
	h.t.Helper()
	cred := filepath.Join(h.root, "hook.url")
	h.write(cred, "https://hook.example.test/in/ADDRESS-CANARY\n", 0o600)
	h.write(h.settingsPath(), fmt.Sprintf(digestHookSettings, cred), 0o600)
	return cred
}

func TestNotifyDigestPreviewPrintsTheCountsAndNothingElse(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	canary, err := fakesecret.Expand("{{fake:github_pat}}")
	if err != nil {
		t.Fatal(err)
	}
	h.seedDigestLog(canary)
	if code := h.run("notify", "digest", "--preview"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	out := h.out.String()
	h.mustContain("stdout", out, "Zaslon: weekly digest", "Week up to 2026-12-01", "Last 7 days: 4 allowed, 2 asked, 1 denied",
		"allowed +4, asked +1, denied +1", "bash.rm (2), net.curl (1)", "Approvals: 0 new, 0 expired", "Open learn suggestions: 0", "zaslon ui")
	h.mustNotContain("output", out+h.errb.String(), canary, "curl "+canary, "rm -rf", "/home/me")
	if len(h.tr.reqs) != 0 {
		t.Error("a preview sends nothing")
	}
}

func TestNotifyDigestPreviewWorksWithoutALogOrSettings(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	if code := h.run("notify", "digest", "--preview"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "Last 7 days: 0 allowed, 0 asked, 0 denied", "Top rules that asked or denied: none")
}

func TestNotifyDigestNeedsPreview(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	for _, args := range [][]string{{"notify", "digest"}, {"notify", "digest", "--now"}, {"notify", "digest", "--preview", "x"}} {
		if code := h.run(args...); code != ExitUsage {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}

func TestNotifyTestDigestSendsTheDigestToOneChannel(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	h.digestSettings()
	h.seedDigestLog("CANARY-TEXT")
	if code := h.run("notify", "test", "phone", "--digest", "--format", "json"); code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, h.out, h.errb)
	}
	if len(h.tr.reqs) != 1 {
		t.Fatalf("requests %d", len(h.tr.reqs))
	}
	body := string(h.tr.reqs[0].Body)
	h.mustContain("request", body, "weekly digest", "bash.rm (2)")
	h.mustNotContain("request", body, "CANARY-TEXT", "rm -rf", "curl CANARY")
	h.vars["CLAUDECODE"] = "1"
	if code := h.run("notify", "test", "phone", "--digest"); code != ExitFail {
		t.Errorf("an agent session sent a digest: exit %d", code)
	}
	if code := h.run("notify", "test", "phone", "--digest", "--digest"); code != ExitUsage {
		t.Errorf("a repeated flag: exit %d", code)
	}
}

func TestNotifyFlushSendsOneDigestPerWeek(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	h.digestSettings()
	h.seedDigestLog("CANARY-TEXT")
	h.vars["CLAUDECODE"] = "1"
	h.run("notify", "flush") // Tuesday: the first flush only remembers the week
	if len(h.tr.reqs) != 0 {
		t.Fatalf("the first flush sent %d messages", len(h.tr.reqs))
	}
	monday := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	h.env.Now = func() time.Time { return monday }
	h.run("notify", "flush")
	h.run("notify", "flush")
	if len(h.tr.reqs) != 1 {
		t.Fatalf("sent %d digests on one Monday", len(h.tr.reqs))
	}
	h.mustContain("request", string(h.tr.reqs[0].Body), "Week up to 2026-12-07")
	h.mustNotContain("request", string(h.tr.reqs[0].Body), "CANARY-TEXT", "rm -rf")
	later := monday.AddDate(0, 0, 7)
	h.env.Now = func() time.Time { return later.Add(time.Hour) }
	h.run("notify", "flush")
	if len(h.tr.reqs) != 2 {
		t.Errorf("the next week sent %d in total", len(h.tr.reqs))
	}
	if !strings.Contains(h.out.String(), "sent 1") {
		t.Errorf("%s", h.out)
	}
}
