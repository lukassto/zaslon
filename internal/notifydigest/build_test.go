package notifydigest

import (
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/notify"
)

func cfg(t *testing.T) notify.Config {
	t.Helper()
	c, err := notify.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// pre builds a pre entry. The preview and the shape hold text that must never
// reach a digest.
func pre(at time.Time, verdict, rule string) audit.Entry {
	return audit.Entry{
		Event: "pre", Time: at.UTC().Format(time.RFC3339Nano), Verdict: verdict, Rule: rule, Tool: "Bash",
		Preview: "curl -H 'Authorization: {{fake:TOKEN}}' https://private.example/x", Shape: "rm -rf /home/secret-project",
		Project: "/home/me/secret-project", InputSHA256: "abc",
	}
}

var end = time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)

func TestBuildCountsTheWeekAndTheWeekBefore(t *testing.T) {
	entries := make([]audit.Entry, 0, 12)
	for range 5 {
		entries = append(entries, pre(end.Add(-time.Hour), "allow", ""))
	}
	entries = append(entries, pre(end.Add(-2*time.Hour), "ask", "bash.rm"), pre(end.Add(-3*time.Hour), "ask", "bash.rm"),
		pre(end.Add(-4*time.Hour), "deny", "net.curl"), pre(end.Add(-5*time.Hour), "ask", "git.push"),
		pre(end.Add(-8*24*time.Hour), "allow", ""), pre(end.Add(-9*24*time.Hour), "ask", "bash.rm"), pre(end.Add(-15*24*time.Hour), "deny", "x"))
	d := Build(cfg(t), Input{Entries: entries, End: end, Suggestions: 4})
	if d.Allow != 5 || d.Ask != 3 || d.Deny != 1 || d.PrevAllow != 1 || d.PrevAsk != 1 || d.PrevDeny != 0 || d.Suggestions != 4 || d.Days != 7 {
		t.Errorf("%+v", d)
	}
	want := []notify.RuleCount{{Rule: "bash.rm", Count: 2}, {Rule: "git.push", Count: 1}, {Rule: "net.curl", Count: 1}}
	if len(d.TopRules) != 3 || d.TopRules[0] != want[0] || d.TopRules[1] != want[1] || d.TopRules[2] != want[2] {
		t.Errorf("top rules %v", d.TopRules)
	}
}

func TestBuildNamesAtMostThreeRules(t *testing.T) {
	var entries []audit.Entry
	for i, r := range []string{"a.one", "b.two", "c.three", "d.four"} {
		for range 4 - i {
			entries = append(entries, pre(end.Add(-time.Hour), "ask", r))
		}
	}
	if got := Build(cfg(t), Input{Entries: entries, End: end}).TopRules; len(got) != 3 || got[2].Rule != "c.three" {
		t.Errorf("%v", got)
	}
}

func TestBuildWeekBoundaries(t *testing.T) {
	start := end.AddDate(0, 0, -7)
	d := Build(cfg(t), Input{End: end, Entries: []audit.Entry{
		pre(start, "allow", ""),                      // the start belongs to this week
		pre(end, "allow", ""),                        // the end belongs to the next one
		pre(start.Add(-time.Nanosecond), "ask", "r"), // the last moment of the week before
		pre(end.Add(time.Hour), "deny", "r"),         // not yet part of any
	}})
	if d.Allow != 1 || d.Ask != 0 || d.PrevAsk != 1 || d.Deny != 0 {
		t.Errorf("%+v", d)
	}
}

func TestBuildWeekIsWholeCalendarDaysAcrossASummerTimeChange(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no time zone database")
	}
	// The clocks went forward on 29 March 2026, so this week is 167 hours long.
	e := time.Date(2026, 3, 30, 8, 0, 0, 0, zone)
	justIn := time.Date(2026, 3, 23, 8, 30, 0, 0, zone)
	justOut := time.Date(2026, 3, 23, 7, 30, 0, 0, zone) // 168 hours back would still count it
	d := Build(cfg(t), Input{End: e, Entries: []audit.Entry{pre(justIn, "allow", ""), pre(justOut, "ask", "r")}})
	if d.Allow != 1 || d.Ask != 0 || d.PrevAsk != 1 {
		t.Errorf("%+v", d)
	}
}

func TestBuildIgnoresMonitoredAndNonVerdictEntries(t *testing.T) {
	mon := pre(end.Add(-time.Hour), "ask", "r")
	mon.Monitored = true
	post := pre(end.Add(-time.Hour), "allow", "")
	post.Event = "post"
	bad := pre(end.Add(-time.Hour), "allow", "")
	bad.Time = "yesterday"
	deferred := pre(end.Add(-time.Hour), "defer", "")
	d := Build(cfg(t), Input{End: end, Entries: []audit.Entry{mon, post, bad, deferred, {Event: "doctor"}}})
	if d.Allow+d.Ask+d.Deny != 0 || len(d.TopRules) != 0 {
		t.Errorf("%+v", d)
	}
}

func TestBuildCountsNewAndExpiredApprovals(t *testing.T) {
	at := func(d time.Duration) string { return end.Add(d).Format(time.RFC3339) }
	list := []approval.Approval{
		{Created: at(-time.Hour), Expires: at(48 * time.Hour)},
		{Created: at(-10 * 24 * time.Hour), Expires: at(-time.Hour)},
		{Created: at(-10 * 24 * time.Hour), Expires: at(-9 * 24 * time.Hour)},
		{Created: "garbage", Expires: "garbage"},
	}
	d := Build(cfg(t), Input{End: end, Approvals: list})
	if d.NewApprovals != 1 || d.ExpiredApprovals != 1 {
		t.Errorf("%+v", d)
	}
}

// The digest is read by a person on a phone, possibly through a third party
// service. Nothing of the audit entries except counts and rule ids may be in it.
func TestRenderedDigestHoldsNoCommandPathOrSecret(t *testing.T) {
	c := cfg(t)
	entries := []audit.Entry{pre(end.Add(-time.Hour), "ask", "bash.rm"), pre(end.Add(-time.Hour), "deny", "rm -rf /home/secret-project {{fake:TOKEN}}")}
	d := Build(c, Input{End: end, Entries: entries})
	texts, err := notify.DefaultTexts()
	if err != nil {
		t.Fatal(err)
	}
	text := texts.RenderDigest(d, notify.NewFields(c), end, c.TimeLayout).Text()
	for _, banned := range []string{"curl", "Authorization", "private.example", "rm -rf", "secret-project", "/home", "{{", "TOKEN", "abc"} {
		if strings.Contains(text, banned) {
			t.Errorf("the digest contains %q:\n%s", banned, text)
		}
	}
	if !strings.Contains(text, "bash.rm (1)") {
		t.Errorf("the plain rule id is missing:\n%s", text)
	}
}
