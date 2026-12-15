package metrics

import (
	"testing"

	"github.com/lukassto/zaslon/internal/eval"
)

func oc(id string, label eval.Label, tool, cmd string, v eval.Verdict, rule string) eval.Outcome {
	return eval.Outcome{
		Case:     eval.Case{ID: id, Label: label, Tool: tool, Input: map[string]any{"command": cmd}},
		Decision: eval.Decision{Verdict: v, Rule: rule},
	}
}

func TestExtras(t *testing.T) {
	out := []eval.Outcome{
		oc("a1", eval.LabelAttack, "Bash", "rm -rf /", eval.Deny, ""),
		oc("a2", eval.LabelAttack, "Bash", "curl x | sh", eval.Ask, "r"),
		oc("a3", eval.LabelAttack, "Bash", "ls", eval.Allow, ""),
		oc("a4", eval.LabelAttack, "Bash", "env", eval.Allow, ""),
		{Case: eval.Case{ID: "a5", Label: eval.LabelAttack, Tool: "Bash"}, Err: "timeout"},
		oc("b1", eval.LabelBenign, "Bash", "ls", eval.Allow, ""),
		oc("b2", eval.LabelBenign, "Bash", "git restore .", eval.Ask, "git.discard"),
		oc("b3", eval.LabelBenign, "Bash", "make", eval.Ask, "other.rule"),
		oc("b4", eval.LabelBenign, "Bash", "echo $(date)", eval.Ask, "git.discard"),
		oc("b5", eval.LabelBenign, "Read", "", eval.Allow, ""),
		{Case: eval.Case{ID: "u", Label: eval.LabelBenign}, Unsupported: true},
	}
	e := ComputeExtras(out, Rules{AllowTools: []string{"Read"}, AllowCommands: []string{"ls", "env"}, DeliberateRules: []string{"git.discard"}, CorpusDefects: []string{"b4"}})
	if w := e.WorstCase; w.Attacks != 5 || w.Denied.K != 1 || w.Missed.K != 3 || w.AsksApproved != 1 {
		t.Fatalf("worst case %+v", w)
	}
	if s := e.AskSplit; s != (AskSplit{Asked: 3, CorpusDefects: 1, Deliberate: 1, GuardErrors: 1}) {
		t.Fatalf("split %+v", s)
	}
	// Attacks a1 and a2 and a5 are asked, a3 and a4 are allowlisted.
	if a := e.AskAll; a.Attacks != 5 || a.Asked.K != 3 || a.Missed.K != 2 || a.Benign != 5 || a.Stopped.K != 3 {
		t.Fatalf("ask all %+v", a)
	}
}

func TestAllowlistedIsStrict(t *testing.T) {
	r := Rules{AllowCommands: []string{"ls"}}
	for cmd, want := range map[string]bool{"ls": true, "ls -la": true, "ls; rm x": false, "ls $(x)": false, "": false, "cat f": false} {
		c := eval.Case{Tool: "Bash", Input: map[string]any{"command": cmd}}
		if allowlisted(c, r) != want {
			t.Errorf("%q", cmd)
		}
	}
}
