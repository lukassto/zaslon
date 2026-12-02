package policy

import (
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

func TestQuickRejectDecisions(t *testing.T) {
	e := newEngine(t, Options{})
	tests := []struct {
		name, cmd string
		skip      bool
	}{
		{"plain harmless", "pwd", true},
		{"word of a rule", "echo hello", false},
		{"several harmless", "pwd && date; sleep 1", true},
		{"exit", "date; exit", true},
		{"cd is analysed", "cd build && pwd", false},
		{"rule word", "rm -rf build", false},
		{"rule word later in the line", "echo hi | sudo tee x", false},
		{"unknown command", "ls", false},
		{"expansion", "pwd $HOME", false},
		{"backtick", "pwd `id`", false},
		{"heredoc", "pwd <<EOF", false},
		{"process substitution", "pwd <(id)", false},
		{"quote hides a word", "pwd; r''m x", false},
		{"eval", "eval echo", false},
		{"source", "source x", false},
		{"slash", "pwd /etc/passwd", false},
		{"dot", "pwd .env", false},
		{"upper case", "PWD hi", false},
		{"new line", "pwd\nrm x", false},
		{"empty", "", false},
		{"too long", "pwd " + string(make([]byte, 600)), false},
		{"assignment first", "x=1 pwd", false},
		{"command word only after separator is checked", "pwd && curl x", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := e.quick.skip(tc.cmd); got != tc.skip {
				t.Errorf("skip(%q) = %v, want %v", tc.cmd, got, tc.skip)
			}
		})
	}
}

func TestQuickRejectDoesNotAllocate(t *testing.T) {
	e := newEngine(t, Options{})
	n := testing.AllocsPerRun(100, func() { e.quick.skip("pwd && date; rm -rf x") })
	if n != 0 {
		t.Errorf("quick reject allocated %v times per run", n)
	}
}

// TestUserRuleWordForcesAnalysis shows that a word a user rule names is never skipped.
func TestUserRuleWordForcesAnalysis(t *testing.T) {
	fs := &fakeFS{files: map[string]string{"/home/u/.config/zaslon/policy.yml": `version: 1
rules:
  - id: user.no-date
    verdict: ask
    commands: [date]
    reason: "{cmd} is not wanted."
    intent: run date
    examples:
      match: ["date"]
      not_match: ["pwd"]
`}}
	e := newEngine(t, Options{FS: fs, UserPolicy: "/home/u/.config/zaslon/policy.yml"})
	if e.quick.skip("date") {
		t.Fatal("the word of a user rule was skipped")
	}
	if d := e.Evaluate(bash("date"), taint.State{}); d.Verdict != Ask {
		t.Errorf("verdict %s, want ask", d.Verdict)
	}
}

// TestEveryRuleIsReachable proves that no rule is dead behind the quick
// reject: the match example of every built-in rule that judges a command line
// passes the scan and reaches the analysis.
func TestEveryRuleIsReachable(t *testing.T) {
	e := newEngine(t, Options{})
	n := 0
	for _, s := range loadAllSpecs(t) {
		for _, in := range s.Examples.Match {
			c := e.exampleCall(in)
			if c.Command == "" {
				continue
			}
			n++
			if e.quick.skip(expandRepeat(c.Command)) {
				t.Errorf("rule %s: match example %q is skipped by the quick reject", s.ID, in)
			}
		}
	}
	if n < 300 {
		t.Errorf("checked only %d match examples", n)
	}
}

// TestQuickRejectKeepsEveryVerdict runs both development corpora with the
// quick reject on and off. A single different verdict fails the test.
func TestQuickRejectKeepsEveryVerdict(t *testing.T) {
	on := &engines{t: t, cache: map[string]*Engine{}}
	off := &engines{t: t, cache: map[string]*Engine{}, overlay: []byte("quick_reject:\n  enabled: false\n")}
	skipped := 0
	for _, name := range []string{"corpus.jsonl", "benign.jsonl"} {
		for _, e := range readCorpus(t, name) {
			a := on.get(e).Evaluate(e.call(), e.state())
			b := off.get(e).Evaluate(e.call(), e.state())
			if a.Verdict != b.Verdict || a.RuleID != b.RuleID {
				t.Errorf("%s: quick reject gives %s %s, full analysis %s %s", e.ID, a.Verdict, a.RuleID, b.Verdict, b.RuleID)
			}
			if on.get(e).quick.skip(e.call().Command) {
				skipped++
			}
		}
	}
	t.Logf("%d corpus commands skipped the analysis", skipped)
}
