package policy

import (
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/blast"
	"github.com/lukassto/zaslon/internal/taint"
)

func TestBuiltInRulesCarryTheirBlastKind(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	tests := []struct {
		cmd  string
		kind string
	}{
		{"rm -rf ../other", blast.KindPathTree},
		{"git push --force origin main", blast.KindGitRewrite},
		{"git reset --hard HEAD~1", blast.KindGitDirty},
		{"git clean -fd", blast.KindGitDirty},
		// Benign twins: no verdict, or a rule without a measurement.
		{"rm -f build/out.o", ""},
		{"git reset --soft HEAD~1", ""},
		{"git push origin main", ""},
		{"git clean -n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.cmd, func(t *testing.T) {
			t.Parallel()
			d := e.Evaluate(bash(tt.cmd), taint.State{})
			if d.Blast != tt.kind {
				t.Errorf("Blast = %q, want %q (verdict %s, rule %s)", d.Blast, tt.kind, d.Verdict, d.RuleID)
			}
		})
	}
}

func TestUserRuleWithAnUnknownBlastKindIsRefused(t *testing.T) {
	t.Parallel()
	spec := RuleSpec{ID: "user.x", Kind: "argv", Verdict: Ask, Reason: "r", Commands: []string{"rm"}, Blast: "nonsense"}
	_, err := newMeta(&spec, &deps{cfg: &Config{}}, nil)
	if err == nil || !strings.Contains(err.Error(), "unknown blast kind") {
		t.Fatalf("error = %v, want an unknown blast kind", err)
	}
}
