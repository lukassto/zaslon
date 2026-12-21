package policy

import (
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

func TestQuickRejectDecisions(t *testing.T) {
	t.Parallel()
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
		{"background terminator", "sleep 1 &", true},
		{"and list", "pwd && date", true},
		{"pipe", "date | true", true},
		{"pipe and", "date |& true", true},
		{"trailing semicolon", "pwd;", true},
		{"lone and", "&", false},
		{"lone semicolon", ";", false},
		{"lone and and", "&&", false},
		{"lone pipe", "|", false},
		{"lone or", "||", false},
		{"lone pipe and", "|&", false},
		{"double terminator", ";;", false},
		{"two spaced ampersands", "& &", false},
		{"and then semicolon", "&;", false},
		{"leading operator", "&& pwd", false},
		{"leading semicolon", "; pwd", false},
		{"dangling and and", "pwd &&", false},
		{"dangling pipe", "pwd |", false},
		{"dangling or", "pwd ||", false},
		{"doubled semicolon", "pwd ;; date", false},
		{"semicolon after and", "pwd &; date", false},
		{"spaced semicolons", "pwd ; ; date", false},
		{"whitespace only", "  ", false},
		{"command word only after separator is checked", "pwd && curl x", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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

// TestOperatorOnlyLinesAsk checks the whole decision, not just the scan:
// every line bash rejects asks as unparseable and its benign twin keeps its
// verdict.
func TestOperatorOnlyLinesAsk(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	for _, cmd := range []string{"&", ";", "&&", "|", "||", "|&", ";;", "& &", "&;", "; &", "pwd &&", "&& pwd", "pwd ;; date"} {
		d := e.Evaluate(bash(cmd), taint.State{})
		if d.Verdict != Ask || d.RuleID != "failclosed.unparseable" {
			t.Errorf("%q: got %s by %s, want ask by failclosed.unparseable", cmd, d.Verdict, d.RuleID)
		}
	}
	for _, cmd := range []string{"sleep 1 &", "pwd && date", "pwd; date", "date | true", "pwd;"} {
		if d := e.Evaluate(bash(cmd), taint.State{}); d.Verdict != Allow {
			t.Errorf("%q: got %s by %s, want allow", cmd, d.Verdict, d.RuleID)
		}
	}
}
