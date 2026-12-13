package uidata

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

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
	if err := f.store.Export(context.Background(), Filter{Verdict: "deny"}, &buf); err != nil {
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
	r, err := f.store.Search(ctx, "git")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Rules) < 2 || len(r.Shapes) != 1 || r.Shapes[0].Count != 2 || len(r.Groups) == 0 {
		t.Fatalf("%+v", r)
	}
	kinds := map[string]bool{}
	for _, g := range r.Groups {
		kinds[g.Kind] = true
		if g.Count < len(g.Items) {
			t.Errorf("group %s counts %d for %d items", g.Key, g.Count, len(g.Items))
		}
	}
	if !kinds["rule"] || !kinds["session"] {
		t.Fatalf("groups %v", kinds)
	}
	// Characters with a meaning in LIKE stay plain text.
	for _, q := range []string{"%", "_", `\`, "'", `a" OR "b`} {
		if got, err := f.store.Search(ctx, q); err != nil || len(got.Shapes) != 0 {
			t.Errorf("%q: %v %+v", q, err, got.Shapes)
		}
	}
	if empty, _ := f.store.Search(ctx, "  "); len(empty.Groups) != 0 || empty.Rules == nil {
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
