package secrets

import (
	"strings"
	"testing"
)

// fixpointInput is the input FuzzRedact found: the header rule redacts the
// last word, which turns a value that looked like a call into a plain value
// for the assignment rule.
const fixpointInput = "Auth:00AuthoriZAtion:NegotiAt("

func TestRedactReachesAFixpoint(t *testing.T) {
	out, findings := tr().Redact(fixpointInput)
	if again, f := tr().Redact(out); again != out || len(f) != 0 && len(f) != len(findings) {
		t.Fatalf("not a fixpoint: %q then %q", out, again)
	}
	if len(findings) == 0 {
		t.Fatal("expected findings")
	}
}

// TestFindingsStayRelativeToTheOriginal checks the contract of later passes:
// offsets refer to the original input, never overlap, and the output is the
// original with exactly those spans replaced.
func TestFindingsStayRelativeToTheOriginal(t *testing.T) {
	out, findings := tr().Redact(fixpointInput)
	var want strings.Builder
	prev := 0
	for i, f := range findings {
		if f.Start < prev || f.End <= f.Start || f.End > len(fixpointInput) {
			t.Fatalf("finding %d invalid: %+v", i, f)
		}
		want.WriteString(fixpointInput[prev:f.Start] + "[REDACTED:" + f.Rule + "]")
		prev = f.End
	}
	want.WriteString(fixpointInput[prev:])
	if out != want.String() {
		t.Fatalf("output %q is not the original with the findings replaced (%q)", out, want.String())
	}
	if len(findings) != 2 || findings[0].Start != len("Auth:") || findings[0].End != findings[1].Start {
		t.Fatalf("later pass spans must be expressed in original offsets: %+v", findings)
	}
}

func TestPassBoundIsHonoured(t *testing.T) {
	one, err := New(Options{Limits: Limits{MaxPasses: 1}})
	if err != nil {
		t.Fatal(err)
	}
	out, findings := one.Redact(fixpointInput)
	if !strings.Contains(out, "authorization-header") || len(findings) != 1 {
		t.Fatalf("a single pass keeps the first answer: %q %v", out, findings)
	}
	if _, err := New(Options{Limits: Limits{MaxPasses: -1}}); err == nil {
		t.Fatal("a negative pass bound was accepted")
	}
}

func TestMapBack(t *testing.T) {
	r := tr()
	findings := []Finding{{Rule: "aa", Start: 2, End: 6}, {Rule: "bb", Start: 8, End: 9}}
	// Input "abcdefghi"; output: "ab" + "[REDACTED:aa]"(13) + "gh" + "[REDACTED:bb]"(13).
	tests := []struct {
		name       string
		in         hit
		start, end int
	}{
		{"before a placeholder", hit{Finding{"x", 0, 2}, 1}, 0, 2},
		{"covers a placeholder", hit{Finding{"x", 1, 16}, 1}, 1, 7},
		{"inside a placeholder", hit{Finding{"x", 4, 8}, 1}, 2, 6},
		{"after a placeholder", hit{Finding{"x", 15, 17}, 1}, 6, 8},
		{"spans two", hit{Finding{"x", 14, 30}, 1}, 2, 9},
		{"inside the last placeholder", hit{Finding{"x", 28, 29}, 1}, 8, 9},
	}
	for _, tc := range tests {
		got := r.mapBack([]hit{tc.in}, findings, 9)
		if len(got) != 1 || got[0].Start != tc.start || got[0].End != tc.end {
			t.Errorf("%s: got %+v, want [%d,%d)", tc.name, got, tc.start, tc.end)
		}
	}
	if got := r.mapBack([]hit{{Finding{"x", 90, 99}, 1}}, findings, 9); len(got) != 0 {
		t.Errorf("a hit outside the output must vanish: %+v", got)
	}
	tail := r.mapBack([]hit{{Finding{"x", 15, 17}, 1}}, []Finding{{Rule: "aa", Start: 2, End: 6}}, 9)
	if len(tail) != 1 || tail[0].Start != 6 || tail[0].End != 8 {
		t.Errorf("text after the last finding must map: %+v", tail)
	}
	if got := r.mapBack(nil, nil, 0); len(got) != 0 {
		t.Errorf("nothing maps to nothing: %+v", got)
	}
}
