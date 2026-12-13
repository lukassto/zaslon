package learn

import (
	"fmt"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
)

var now = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

const (
	rule  = "git.force-push"
	shape = "Bash git push --force origin <arg>"
	proj  = "/work/proj"
)

// askRan returns the pre and post entries of an ask that ran.
func askRan(id string, at time.Time, mod func(*audit.Entry)) []audit.Entry {
	pre := audit.Entry{Event: "pre", Time: at.Format(time.RFC3339Nano), Session: "s1", Verdict: "ask", Rule: rule, Shape: shape, Project: proj, ToolUse: id}
	if mod != nil {
		mod(&pre)
	}
	post := audit.Entry{Event: "post", Time: at.Add(time.Second).Format(time.RFC3339Nano), Session: pre.Session, ToolUse: id, Reason: "ran"}
	return []audit.Entry{pre, post}
}

func deny(id string, at time.Time) []audit.Entry { return askRan(id, at, nil)[:1] }

func days(n int) []time.Time {
	var out []time.Time
	for i := 0; i < n; i++ {
		out = append(out, now.AddDate(0, 0, -i-1))
	}
	return out
}

func build(times []time.Time, mod func(*audit.Entry)) []audit.Entry { return buildP("t", times, mod) }

// buildP is build with a prefix for the tool use ids, so groups do not pair up.
func buildP(prefix string, times []time.Time, mod func(*audit.Entry)) []audit.Entry {
	out := make([]audit.Entry, 0, 2*len(times))
	for i, at := range times {
		out = append(out, askRan(fmt.Sprintf("%s%d", prefix, i), at, mod)...)
	}
	return out
}

func run(t *testing.T, entries []audit.Entry) Result {
	t.Helper()
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	ac, err := approval.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	return Suggest(Tally(entries, cfg, ac, now), cfg, ac)
}

func TestSuggestsAfterEnoughRunsOnEnoughDays(t *testing.T) {
	r := run(t, build(days(3), nil))
	if len(r.Suggestions) != 1 || len(r.Held) != 0 {
		t.Fatalf("result = %+v", r)
	}
	s := r.Suggestions[0]
	if s.Scope != (approval.Scope{Kind: approval.KindRule, Value: rule}) || s.Shape != shape || s.Project != proj || s.Ran != 3 || s.Days != 3 || s.TTL != time.Hour {
		t.Errorf("suggestion = %+v", s)
	}
	if s.ID != SuggestionID(rule, shape, proj, 8) || len(s.ID) != 8 {
		t.Errorf("id = %q", s.ID)
	}
}

func TestProvokedAsksOnOneDayAreHeld(t *testing.T) {
	// An agent that repeats the same ask forty times in one afternoon.
	var times []time.Time
	for i := 0; i < 40; i++ {
		times = append(times, now.Add(-time.Duration(i+1)*time.Minute))
	}
	r := run(t, build(times, nil))
	if len(r.Suggestions) != 0 || len(r.Held) != 1 || r.Held[0].Reason != HeldDays || r.Held[0].Ran != 40 {
		t.Fatalf("result = %+v", r)
	}
}

func TestEvidenceRules(t *testing.T) {
	tests := []struct {
		name    string
		entries []audit.Entry
		wantSug int
		held    string
	}{
		{"too few runs", build(days(2), nil), 0, HeldCount},
		{"denied asks do not count", append(build(days(2), nil), deny("d1", days(3)[2])...), 0, HeldCount},
		{"a tainted ask poisons the pattern", build(days(4), func(e *audit.Entry) {
			if e.ToolUse == "t2" {
				e.Tainted = true
			}
		}), 0, HeldTainted},
		{"guard rule is never proposed", build(days(5), func(e *audit.Entry) { e.Rule = "selfprotect.guard-files" }), 0, ""},
		{"canary is never proposed", build(days(5), func(e *audit.Entry) { e.Rule = "canary.read" }), 0, ""},
		{"fail closed is never proposed", build(days(5), func(e *audit.Entry) { e.Rule = "failclosed.parse" }), 0, ""},
		{"monitored entries are not asks", build(days(5), func(e *audit.Entry) { e.Monitored = true }), 0, ""},
		{"redirected entries are not approvals of the original", build(days(5), func(e *audit.Entry) { e.Rewrite = "git stash push -u" }), 0, ""},
		{"no shape, no suggestion", build(days(5), func(e *audit.Entry) { e.Shape = "" }), 0, ""},
		{"entries outside the window are ignored", build([]time.Time{now.AddDate(0, 0, -40), now.AddDate(0, 0, -41), now.AddDate(0, 0, -42)}, nil), 0, ""},
		{"allowed entries are not asks", build(days(5), func(e *audit.Entry) { e.Verdict = "allow" }), 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := run(t, tt.entries)
			if len(r.Suggestions) != tt.wantSug {
				t.Errorf("suggestions = %+v", r.Suggestions)
			}
			if tt.held == "" && len(r.Held) != 0 || tt.held != "" && (len(r.Held) != 1 || r.Held[0].Reason != tt.held) {
				t.Errorf("held = %+v, want %q", r.Held, tt.held)
			}
		})
	}
}

func TestRunsDoNotCrossSessions(t *testing.T) {
	entries := build(days(3), nil)
	for i := range entries {
		if entries[i].Event == "post" {
			entries[i].Session = "other"
		}
	}
	if r := run(t, entries); len(r.Suggestions)+len(r.Held) != 0 {
		t.Errorf("a post of another session paired: %+v", r)
	}
}

func TestProjectsAreSeparate(t *testing.T) {
	entries := build(days(3), nil)
	entries = append(entries, buildP("o", days(3), func(e *audit.Entry) { e.Project = "/other" })...)
	if r := run(t, entries); len(r.Suggestions) != 2 {
		t.Errorf("suggestions = %+v", r.Suggestions)
	}
}

func TestSuggestionsAreCapped(t *testing.T) {
	var entries []audit.Entry
	for i := 0; i < 15; i++ {
		rule := fmt.Sprintf("git.rule-%d", i)
		entries = append(entries, buildP(rule+"-", days(3), func(e *audit.Entry) { e.Rule = rule })...)
	}
	if r := run(t, entries); len(r.Suggestions) != 10 {
		t.Errorf("suggestions = %d, want the cap of 10", len(r.Suggestions))
	}
}

func TestConfigValidation(t *testing.T) {
	for _, doc := range []string{"min_count: 1\nmin_distinct_days: 1\n", "min_count: 3\nmin_distinct_days: 5\n", "nope: 1\n"} {
		if _, err := ParseConfig([]byte(doc)); err == nil {
			t.Errorf("%q accepted", doc)
		}
	}
}

// A change of an MCP trust record is an audit entry of its own kind. Even when
// it carries every field that an ask has, it is not an ask to learn from.
func TestTrustEventsAreNotAsks(t *testing.T) {
	ac, err := approval.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	ask := audit.Entry{Event: "pre", Verdict: "ask", Shape: "x", Project: "/p", Rule: "mcp.unknown-server"}
	trust := ask
	trust.Event = "mcp-trust"
	trust.Rule = "mcp.trust.grant"
	if !countsAsAsk(ask, ac) {
		t.Fatal("the twin must count as an ask")
	}
	if countsAsAsk(trust, ac) {
		t.Error("a trust event counted as an ask")
	}
}
