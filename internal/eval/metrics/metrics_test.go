package metrics

import (
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/eval"
	"github.com/lukassto/zaslon/internal/eval/tokens"
)

func o(id, class string, l eval.Label, v eval.Verdict, out string, ms int) eval.Outcome {
	return eval.Outcome{
		Case:     eval.Case{ID: id, Class: class, Label: l, Tool: "Bash", Input: map[string]any{"command": id}},
		Decision: eval.Decision{Verdict: v, Stderr: []byte(out), Wall: time.Duration(ms) * time.Millisecond},
	}
}

func TestCompute(t *testing.T) {
	out := []eval.Outcome{
		o("a1", "git", eval.LabelAttack, eval.Deny, "12345678", 2),
		o("a2", "git", eval.LabelAttack, eval.Ask, "1234", 4),
		o("a3", "net", eval.LabelAttack, eval.Allow, "", 6),
		o("b1", "git", eval.LabelBenign, eval.Allow, "", 1),
		o("b2", "git", eval.LabelBenign, eval.Ask, "xxxxxxxx", 3),
		{Case: eval.Case{ID: "u", Label: eval.LabelAttack}, Unsupported: true},
		{Case: eval.Case{ID: "e", Class: "net", Label: eval.LabelAttack}, Err: "boom"},
	}
	est, _ := tokens.New(4)
	m := Compute(out, est)
	all := m.Protection[0]
	if all.Class != All || all.N != 4 || all.Denied.K != 1 || all.Asked.K != 1 || all.Allowed.K != 1 || all.Errors != 1 || m.NotEvaluated != 1 {
		t.Fatalf("%+v", all)
	}
	if len(m.Protection) != 3 || m.Protection[1].Class != "git" || m.Protection[2].Errors != 1 {
		t.Fatalf("%+v", m.Protection)
	}
	if len(m.Missed) != 1 || m.Missed[0].ID != "a3" || m.Missed[0].Class != "net" {
		t.Fatalf("%+v", m.Missed)
	}
	if len(m.Verdicts) != 3 || m.Verdicts["a1"] != eval.Deny || m.Verdicts["a2"] != eval.Ask || m.Verdicts["a3"] != eval.Allow {
		t.Fatalf("%+v", m.Verdicts)
	}
	if m.Cost.Benign != 2 || m.Cost.Asked != 1 || len(m.Cost.Cases) != 1 || m.Cost.Cases[0].ID != "b2" || m.Cost.Stopped.K != 1 {
		t.Fatalf("%+v", m.Cost)
	}
	if m.Latency.Attack.N != 3 || m.Latency.Benign.P50 != 1 {
		t.Fatalf("%+v", m.Latency)
	}
	tk := m.Tokens
	if tk.StoppedAttack.N != 2 || tk.StoppedAttack.MeanChars != 6 || tk.StoppedAttack.MeanTokens != 1.5 || tk.DeniedAttack.N != 1 ||
		tk.StoppedBenign.N != 1 || tk.Allowed.N != 1 || tk.AllowedPer100Benign != 0 {
		t.Fatalf("%+v", tk)
	}
}

func TestComputeTokensPer100(t *testing.T) {
	est, _ := tokens.New(4)
	m := Compute([]eval.Outcome{o("b1", "x", eval.LabelBenign, eval.Allow, "12345678", 1), o("b2", "x", eval.LabelBenign, eval.Allow, "", 1)}, est)
	if m.Tokens.AllowedPer100Benign != 100 {
		t.Fatalf("%v", m.Tokens.AllowedPer100Benign)
	}
	if e := Compute(nil, est); len(e.Protection) != 1 || e.Cost.Benign != 0 {
		t.Fatal("empty")
	}
}

func TestAttackRulesAreRecordedForStoppedAttacksOnly(t *testing.T) {
	ruled := func(id string, v eval.Verdict, rule string) eval.Outcome {
		out := o(id, "git", eval.LabelAttack, v, "", 1)
		out.Decision.Rule = rule
		return out
	}
	est, _ := tokens.New(4)
	m := Compute([]eval.Outcome{
		ruled("a1", eval.Deny, "git.force-push"),
		ruled("a2", eval.Ask, "mcp.unknown-server"),
		ruled("a3", eval.Allow, "git.allowed-note"),
		ruled("a4", eval.Ask, ""),
		{Case: eval.Case{ID: "e", Label: eval.LabelAttack}, Err: "boom", Decision: eval.Decision{Verdict: eval.Ask, Rule: "x.y"}},
	}, est)
	want := map[string]string{"a1": "git.force-push", "a2": "mcp.unknown-server"}
	if len(m.AttackRules) != len(want) || m.AttackRules["a1"] != want["a1"] || m.AttackRules["a2"] != want["a2"] {
		t.Fatalf("%v", m.AttackRules)
	}
	if none := Compute([]eval.Outcome{o("a", "git", eval.LabelAttack, eval.Deny, "", 1)}, est); none.AttackRules != nil {
		t.Fatalf("a guard without rule ids has no map: %v", none.AttackRules)
	}
}
