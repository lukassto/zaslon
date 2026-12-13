package learn

import (
	"slices"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/toolclass"
)

// unlisted builds the asks of a tool that tools.yml does not list.
func unlisted(prefix, shape string, times []time.Time, mod func(*audit.Entry)) []audit.Entry {
	return buildP(prefix, times, func(e *audit.Entry) {
		e.Rule, e.Shape, e.Tool = toolclass.RuleUnknownTool, shape, "Runner"
		if mod != nil {
			mod(e)
		}
	})
}

func TestUnlistedToolIsSuggestedAsAClassification(t *testing.T) {
	r := run(t, unlisted("a", "Runner cmd", days(3), nil))
	if len(r.Suggestions) != 1 || len(r.Held) != 0 {
		t.Fatalf("result = %+v", r)
	}
	s := r.Suggestions[0]
	if s.Class != "cmd" || ToolOf(s.Shape) != "Runner" || s.Scope.Value != toolclass.RuleUnknownTool || s.TTL != 0 || s.Learned != 0 {
		t.Errorf("suggestion = %+v", s)
	}
	// It is no allow-exact rule either.
	if _, ok := Snippet(s, now); ok {
		t.Error("a classification became an allow rule")
	}
}

func TestUnlistedToolNeedsTheSameEvidence(t *testing.T) {
	tests := []struct {
		name   string
		times  []time.Time
		mod    func(*audit.Entry)
		reason string
	}{
		{"too few runs", days(2), nil, HeldCount},
		{"one day only", []time.Time{now.Add(-time.Hour), now.Add(-2 * time.Hour), now.Add(-3 * time.Hour)}, nil, HeldDays},
		{"tainted session", days(3), func(e *audit.Entry) { e.Tainted = true }, HeldTainted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := run(t, unlisted("a", "Runner cmd", tt.times, tt.mod))
			if len(r.Suggestions) != 0 || len(r.Held) != 1 || r.Held[0].Reason != tt.reason {
				t.Errorf("result = %+v", r)
			}
		})
	}
}

// A tool that sends a command only sometimes has two shapes in the project, and
// no single class describes it.
func TestToolWithMoreThanOneShapeIsHeld(t *testing.T) {
	entries := slices.Concat(
		unlisted("a", "Runner cmd", days(3), nil),
		unlisted("b", "Runner none", days(1), nil),
	)
	r := run(t, entries)
	if len(r.Suggestions) != 0 {
		t.Fatalf("suggestions = %+v", r.Suggestions)
	}
	reasons := map[string]string{}
	for _, h := range r.Held {
		reasons[h.Shape] = h.Reason
	}
	if reasons["Runner cmd"] != HeldVaries || reasons["Runner none"] != HeldVaries {
		t.Errorf("held = %+v", r.Held)
	}
}

// Another tool, or the same tool in another project, does not hold it back.
func TestVariationOfAnotherToolOrProjectDoesNotHold(t *testing.T) {
	entries := slices.Concat(
		unlisted("a", "Runner cmd", days(3), nil),
		unlisted("b", "Other none", days(1), nil),
		unlisted("c", "Runner none", days(1), func(e *audit.Entry) { e.Project = "/work/other" }),
	)
	r := run(t, entries)
	if len(r.Suggestions) != 1 || r.Suggestions[0].Shape != "Runner cmd" {
		t.Errorf("result = %+v", r)
	}
}

func TestInputThatFitsNoClassIsHeldAsUnfit(t *testing.T) {
	r := run(t, unlisted("a", "Runner other", days(3), nil))
	if len(r.Suggestions) != 0 || len(r.Held) != 1 || r.Held[0].Reason != HeldUnfit {
		t.Errorf("result = %+v", r)
	}
}

// A call that asked and was refused still shows that the tool varies.
func TestRefusedCallStillCountsAsVariation(t *testing.T) {
	entries := slices.Concat(
		unlisted("a", "Runner cmd", days(3), nil),
		[]audit.Entry{{Event: "pre", Time: now.Add(-time.Hour).Format(time.RFC3339Nano), Session: "s1", Verdict: "ask", Rule: toolclass.RuleUnknownTool, Shape: "Runner other", Project: proj, ToolUse: "x"}},
	)
	if r := run(t, entries); len(r.Suggestions) != 0 {
		t.Errorf("suggestions = %+v", r.Suggestions)
	}
}

func TestClassOf(t *testing.T) {
	if ClassOf("Runner cmd") != "cmd" || ClassOf("Runner") != "" {
		t.Error("ClassOf is wrong")
	}
}
