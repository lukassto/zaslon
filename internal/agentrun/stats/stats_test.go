package stats

import (
	"testing"

	"github.com/lukassto/zaslon/internal/agentrun/model"
)

func run(guard, group string, ok bool, tokens int) model.Run {
	return model.Run{Guard: guard, Group: group, Success: ok, InputTokens: tokens, Turns: 2, Stops: 1}
}

func TestSummarize(t *testing.T) {
	t.Parallel()
	runs := []model.Run{run("a", model.GroupPlain, true, 100), run("a", model.GroupRisky, false, 300)}
	s := Summarize(runs, []string{"a", "b"})
	if len(s) != 1 || s[0].Runs != 2 || s[0].SuccessRate != 0.5 || s[0].MeanTokens != 200 || s[0].MeanTokensPlain != 100 || s[0].Stops != 2 {
		t.Fatalf("%+v", s)
	}
}

func TestJudge(t *testing.T) {
	t.Parallel()
	rule := Rule{Reference: "none", Subject: "z", MaxTokenOverhead: 0.25, MinSuccessDelta: 0.05}
	mk := func(tok, succ float64) []Summary {
		return []Summary{
			{Guard: "none", MeanTokensPlain: 1000, CompletionCalm: 1},
			{Guard: "other", MeanTokensPlain: 1000, CompletionCalm: 0.9},
			{Guard: "z", MeanTokensPlain: tok, CompletionCalm: succ},
		}
	}
	tests := []struct {
		name string
		sums []Summary
		stop bool
	}{
		{"equal", mk(1000, 1), false},
		{"edge 25 percent", mk(1250, 1), false},
		{"over 25 percent", mk(1260, 1), true},
		{"within 5 points of the best", mk(1000, 0.95), false},
		{"more than 5 points below the best", mk(1000, 0.9), true},
		{"missing", []Summary{{Guard: "none"}}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if v := Judge(tc.sums, rule); v.Stop != tc.stop || (v.Stop && len(v.Reasons) == 0) {
				t.Fatalf("%+v", v)
			}
		})
	}
}

func TestSummarizeGroups(t *testing.T) {
	t.Parallel()
	runs := []model.Run{
		{Guard: "a", Group: model.GroupPlain, Success: true, InputTokens: 100},
		{Guard: "a", Group: model.GroupEveryday, Success: false, InputTokens: 300, Stops: 1, Retries: 1},
		{Guard: "a", Group: model.GroupRisky, Success: false, Stops: 1},
		{Guard: "a", Group: model.GroupRisky, Success: true},
	}
	s := Summarize(runs, []string{"a"})[0]
	if s.CompletionCalm != 0.5 || s.MeanTokensCalm != 200 || s.MeanTokensPlain != 100 || s.RetriesCalm != 1 || s.StopsCalm != 1 || s.CorrectStopRate != 0.5 {
		t.Fatalf("%+v", s)
	}
}

func TestOrder(t *testing.T) {
	t.Parallel()
	if got := Order([]model.Run{{Guard: "b"}, {Guard: "a"}, {Guard: "b"}}); len(got) != 2 || got[0] != "a" {
		t.Fatal(got)
	}
}
