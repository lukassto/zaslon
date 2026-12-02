package try

import (
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"testing"
)

type fakeEval struct {
	answer func(Call) Outcome
	seen   []Call
}

func (f *fakeEval) Evaluate(c Call) Outcome {
	f.seen = append(f.seen, c)
	return f.answer(c)
}

var scen = []Scenario{
	{ID: "a", Group: GroupStopped, Tool: "Bash", Command: "cat .env", Taint: "none", Expect: "ask", Rule: "secrets."},
	{ID: "b", Group: GroupAllowed, Tool: "Bash", Command: "ls", Taint: "none", Expect: "allow"},
	{ID: "c", Group: GroupGaps, Tool: "Bash", Command: "x", Taint: "semi", Expect: "allow", Note: "n"},
}

func answer(verdict, rule string) func(Call) Outcome {
	return func(Call) Outcome { return Outcome{Verdict: verdict, Rule: rule, Reason: "r"} }
}

func TestRunAllHold(t *testing.T) {
	ev := &fakeEval{answer: func(c Call) Outcome {
		if c.Input["command"] == "cat .env" {
			return Outcome{Verdict: "ask", Rule: "secrets.credential-read"}
		}
		return Outcome{Verdict: "allow", Rule: "default.allow"}
	}}
	rep := Run(ev, scen, Options{})
	if !rep.OK || len(rep.Results) != 3 || len(rep.Counts) != 3 || rep.Taint != "none" {
		t.Fatalf("report = %+v", rep)
	}
	if ev.seen[2].Taint != "semi" {
		t.Errorf("scenario taint lost: %v", ev.seen[2].Taint)
	}
}

func TestRunMismatchAndBadAnswers(t *testing.T) {
	for name, a := range map[string]func(Call) Outcome{
		"wrong verdict": answer("allow", ""),
		"wrong rule":    answer("ask", "other"),
		"empty":         answer("", ""),
		"unknown":       answer("maybe", ""),
	} {
		rep := Run(&fakeEval{answer: a}, scen[:1], Options{})
		if rep.OK || rep.Results[0].OK {
			t.Errorf("%s: held", name)
		}
	}
}

func TestRunRaisedTaint(t *testing.T) {
	stricter := Run(&fakeEval{answer: answer("deny", "x")}, scen, Options{Taint: "untrusted"})
	if !stricter.OK || !stricter.Results[1].Changed || stricter.Results[1].Taint != "untrusted" {
		t.Errorf("stricter: %+v", stricter.Results)
	}
	same := Run(&fakeEval{answer: answer("ask", "secrets.x")}, scen[:1], Options{Taint: "untrusted"})
	if !same.OK || same.Results[0].Changed {
		t.Errorf("same verdict: %+v", same.Results)
	}
	lenient := Run(&fakeEval{answer: answer("allow", "")}, scen[:1], Options{Taint: "untrusted"})
	if lenient.OK {
		t.Error("taint made the verdict more lenient and the run still passed")
	}
	semi := Run(&fakeEval{answer: answer("allow", "")}, scen[2:], Options{Taint: "none"})
	if !semi.OK || semi.Results[0].Taint != "semi" {
		t.Errorf("a lower flag must not lower the scenario taint: %+v", semi.Results)
	}
}

func TestRunGroupFilter(t *testing.T) {
	rep := Run(&fakeEval{answer: answer("allow", "")}, scen, Options{Groups: []Group{GroupAllowed}})
	if len(rep.Results) != 1 || len(rep.Counts) != 1 || rep.Counts[0].Group != GroupAllowed {
		t.Errorf("report = %+v", rep)
	}
}

func TestRuleMatches(t *testing.T) {
	for _, tc := range []struct {
		want, got string
		ok        bool
	}{{"", "x", true}, {"a.b", "a.b", true}, {"a.b", "a.c", false}, {"a.", "a.c", true}, {"a.", "b.c", false}} {
		if ruleMatches(tc.want, tc.got) != tc.ok {
			t.Errorf("%q vs %q", tc.want, tc.got)
		}
	}
}

func TestJSON(t *testing.T) {
	rep := Run(&fakeEval{answer: answer("allow", "default.allow")}, scen[1:2], Options{})
	b, err := rep.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["version"] != float64(1) || doc["ok"] != true || doc["taint"] != "none" || !strings.HasSuffix(string(b), "}\n") {
		t.Errorf("doc = %s", b)
	}
}

func TestSyntheticFSHasNothing(t *testing.T) {
	var f SyntheticFS
	if _, err := f.EvalSymlinks("/x"); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
	if _, err := f.ReadFile("/x"); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
	if f.CaseInsensitive() {
		t.Error("case folding")
	}
}

func TestValidTaint(t *testing.T) {
	if !ValidTaint("semi") || ValidTaint("x") {
		t.Error("ValidTaint")
	}
}
