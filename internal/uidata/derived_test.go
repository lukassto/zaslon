package uidata

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/uiapi"
)

func (f *fixture) seedDecisions() {
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Rule: "", Session: "sx", Preview: "ls"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "deny", Rule: "git.force-push", Session: "sx", Preview: "git push -f"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "ask", Rule: "git.reset-hard", Session: "sx", ToolUse: "t1", Shape: "Bash git reset --hard <arg>", Project: "/p"})
	f.add(audit.Entry{Event: "post", Tool: "Bash", Session: "sx", ToolUse: "t1"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "ask", Rule: "git.reset-hard", Session: "sx", ToolUse: "t2", Shape: "Bash git reset --hard <arg>", Project: "/p"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Rule: "git.reset-hard", Session: "sx", Approval: "ab12", Reason: "approval"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Rule: "git.reset-hard", Session: "sx", Approval: "cd34", Reason: "release.dir"})
	f.add(audit.Entry{Event: "learn_apply", Tool: "learn", ConfirmedBy: "ui"})
	f.refresh()
}

// seedDeciders adds one call for each decider that needs a look at another
// entry: a learned approval, a classified tool and monitor mode.
func (f *fixture) seedDeciders() {
	f.add(audit.Entry{Event: "learn_apply", Tool: "learn", Approval: "le11", ConfirmedBy: "ui", Reason: LearnedReason, Shape: "Bash pnpm install", Project: "/p"})
	f.add(audit.Entry{Event: "learn_apply", Tool: "learn", Approval: "tc22", ConfirmedBy: "ui", Reason: ToolClassReason, Shape: "xy_run command"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Rule: "pkg.install", Session: "sy", Approval: "le11"})
	f.add(audit.Entry{Tool: "xy_run", Verdict: "allow", Rule: "", Session: "sy"})
	f.add(audit.Entry{Tool: "xy_run", Verdict: "ask", Rule: unknownToolRule, Session: "sy", Shape: "xy_run other"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "deny", Rule: "git.force-push", Session: "sy", Monitored: true})
	f.refresh()
}

func TestDerivedDecidedByAndOutcome(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedDecisions()
	ctx := context.Background()
	all, err := f.store.Activity(ctx, Filter{}, 50)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"rule": 2, "human_yes": 1, "human_no": 1, "approval": 1, "release": 1}
	for _, c := range all.Facets.DecidedBy {
		want[c.Value] -= c.Count
	}
	for k, v := range want {
		if v != 0 {
			t.Errorf("decided_by %s is off by %d: %+v", k, v, all.Facets.DecidedBy)
		}
	}
	byOutcome := map[string]string{}
	for _, e := range all.Items {
		byOutcome[e.ToolUse+"/"+e.Verdict+"/"+e.DecidedBy] = e.Outcome
	}
	for key, out := range map[string]string{"t1/ask/human_yes": "ran", "t2/ask/human_no": "stopped", "/deny/rule": "stopped"} {
		if byOutcome[key] != out {
			t.Errorf("%s: outcome %q, want %q (%v)", key, byOutcome[key], out, byOutcome)
		}
	}
	ui, _ := f.store.Activity(ctx, Filter{Event: EventAll, DecidedBy: "ui"}, 10)
	if ui.Total != 1 {
		t.Fatalf("ui total %d", ui.Total)
	}
	for _, e := range all.Items {
		if e.Event != "pre" {
			t.Errorf("a %s entry in the call list", e.Event)
		}
	}
}

func TestDecidedByTellsLearnedClassAndMonitorApart(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedDeciders()
	all, err := f.store.Activity(context.Background(), Filter{}, 50)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, c := range all.Facets.DecidedBy {
		got[c.Value] = c.Count
	}
	want := map[string]int{"learned": 1, "tool_class": 1, "human_no": 1, "monitor": 1}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("decided_by %s = %d, want %d (%v)", k, got[k], v, got)
		}
	}
	ov, err := f.store.Overview(context.Background(), 30, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if ov.Breakdowns.DecidedBy.Total != 4 || ov.Breakdowns.DecidedBy.Dimension != "decided_by" {
		t.Errorf("overview breakdown: %+v", ov.Breakdowns.DecidedBy)
	}
}

func TestMultiValueFilterAndHours(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedDecisions()
	ctx := context.Background()
	two, _ := f.store.Activity(ctx, Filter{Verdict: "ask,deny"}, 50)
	if two.Total != 3 {
		t.Fatalf("ask,deny: %d", two.Total)
	}
	both, _ := f.store.Activity(ctx, Filter{Verdict: "ask,deny", DecidedBy: "human_yes,rule"}, 50)
	if both.Total != 2 {
		t.Fatalf("two facets must both match: %d", both.Total)
	}
	if _, err := f.store.Activity(ctx, Filter{Verdict: "a') OR ('1'='1"}, 5); err != nil {
		t.Fatalf("a quote in a value broke the query: %v", err)
	}
	if len(two.Series) != 1 || two.Series[0].Ask != 2 || two.Series[0].Deny != 1 || !strings.HasSuffix(two.Series[0].Time, ":00:00Z") {
		t.Fatalf("series %+v", two.Series)
	}
	// The facet of a field ignores its own filter and keeps the other choices.
	if len(two.Facets.Verdict) != 3 {
		t.Fatalf("verdict facet %+v", two.Facets.Verdict)
	}
}

func TestExportIsJSONLinesOfTheFilteredRange(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedDecisions()
	var buf bytes.Buffer
	if err := f.store.Export(context.Background(), Filter{Verdict: "deny"}, FormatJSONL, &buf); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("%d lines: %s", len(lines), buf.String())
	}
	var e uiapi.Event
	if err := json.Unmarshal([]byte(lines[0]), &e); err != nil || e.Rule != "git.force-push" || e.Outcome != "stopped" {
		t.Fatalf("%+v %v", e, err)
	}
}

func TestSearchGroupsByRuleAndSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedDecisions()
	ctx := context.Background()
	r, err := f.store.Search(ctx, "git", SearchPage{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Rules) < 2 || len(r.Shapes) != 1 || r.Shapes[0].Count != 2 || len(r.Groups) == 0 {
		t.Fatalf("%+v", r)
	}
	for _, kind := range []string{GroupRule, GroupSession} {
		got, err := f.store.Search(ctx, "git", SearchPage{Group: kind})
		if err != nil || len(got.Groups) == 0 || got.TotalGroups != len(got.Groups) {
			t.Fatalf("%s: %+v %v", kind, got, err)
		}
		for _, g := range got.Groups {
			if g.Kind != kind || g.Count < len(g.Items) {
				t.Errorf("group %s %s counts %d for %d items", g.Kind, g.Key, g.Count, len(g.Items))
			}
		}
	}
	// Characters with a meaning in LIKE stay plain text.
	for _, q := range []string{"%", "_", `\`, "'", `a" OR "b`} {
		if got, err := f.store.Search(ctx, q, SearchPage{}); err != nil || len(got.Shapes) != 0 {
			t.Errorf("%q: %v %+v", q, err, got.Shapes)
		}
	}
	if empty, _ := f.store.Search(ctx, "  ", SearchPage{}); len(empty.Groups) != 0 || empty.Rules == nil {
		t.Fatalf("%+v", empty)
	}
}

func TestSessionRowCountsOutcomes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedDecisions()
	l, err := f.store.Sessions(context.Background(), 0, 10)
	if err != nil || len(l.Items) != 1 {
		t.Fatalf("%+v %v", l, err)
	}
	s := l.Items[0]
	if s.Ran != 4 || s.Stopped != 2 || s.SubagentTypes == nil || s.TaintSource != "" {
		t.Fatalf("%+v", s)
	}
}

func TestSessionsCarryTheTimeOfTheirFirstTaint(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Session: "clean", Preview: "ls"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Session: "dirty", Preview: "ls"})
	f.add(audit.Entry{Tool: "WebFetch", Verdict: "allow", Session: "dirty", Tainted: true, Project: "/p"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "ask", Session: "dirty", Tainted: true, Project: "/p"})
	f.refresh()
	list, err := f.store.Sessions(context.Background(), 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 2 {
		t.Fatalf("%+v", list.Items)
	}
	for _, s := range list.Items {
		if s.Tainted != (s.TaintAt != "") || (s.Tainted && s.TaintAt < s.First) {
			t.Errorf("taint_at %q of a session with tainted=%v, first call %q", s.TaintAt, s.Tainted, s.First)
		}
	}
	tainted, err := f.store.TaintedSessions(context.Background(), 0, 5)
	if err != nil || len(tainted) != 1 || tainted[0].Calls != 3 || tainted[0].Project != "/p" {
		t.Fatalf("%+v %v", tainted, err)
	}
}

func TestSessionAgentAndConfirmedFacets(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Session: "s1", Host: "claude-code", Preview: "ls"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Session: "s1", Host: "claude-code", Preview: "pwd"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "ask", Session: "s2", Host: "codex", Preview: "make"})
	f.refresh()
	ctx := context.Background()
	all, err := f.store.Activity(ctx, Filter{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	counts := func(cs []uiapi.Count) map[string]int {
		m := map[string]int{}
		for _, c := range cs {
			m[c.Value] = c.Count
		}
		return m
	}
	// The index keeps the hash of the session id, so the test reads the counts, not the names.
	if sc := all.Facets.Session; len(sc) != 2 || sc[0].Count != 2 || sc[1].Count != 1 {
		t.Errorf("session facet: %v", sc)
	}
	if got := counts(all.Facets.Agent); got["claude-code"] != 2 || got["codex"] != 1 {
		t.Errorf("agent facet: %v", got)
	}
	if got := counts(all.Facets.ConfirmedBy); got["none"] != 3 || len(got) != 1 {
		t.Errorf("confirmed_by facet: %v", got)
	}
	one, err := f.store.Activity(ctx, Filter{Host: "codex", ConfirmedBy: "none"}, 10)
	if err != nil || one.Total != 1 || one.Items[0].Preview != "make" {
		t.Fatalf("host filter: %v %+v", err, one.Items)
	}
	// A facet ignores its own filter, so the other agents stay visible.
	if got := counts(one.Facets.Agent); got["claude-code"] != 2 {
		t.Errorf("agent facet under its own filter: %v", got)
	}
}
