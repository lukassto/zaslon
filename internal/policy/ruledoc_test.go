package policy

import (
	"errors"
	"strings"
	"testing"
)

func TestBuiltinRuleDocReadsTheRuleAsWritten(t *testing.T) {
	t.Parallel()
	doc, err := BuiltinRuleDoc("git.force-push-protected")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(doc.YAML, "id: git.force-push-protected") || !strings.Contains(doc.YAML, "verdict: deny") {
		t.Errorf("the YAML is not the rule: %q", doc.YAML)
	}
	if doc.Reason == "" || doc.Blast == "" || len(doc.Examples.Match) == 0 || len(doc.Examples.NotMatch) == 0 {
		t.Errorf("fields are missing: %+v", doc)
	}
	if _, err := BuiltinRuleDoc("git.no-such-rule"); !errors.Is(err, ErrNoSuchRule) {
		t.Errorf("an unknown rule: %v", err)
	}
}

func TestRuleDocFromAUserFile(t *testing.T) {
	t.Parallel()
	raw := []byte("version: 1\nrules:\n  # keep builds fast\n  - id: user.a\n    verdict: ask\n    reason: first\n    examples:\n      match: [one]\n      not_match: [two]\n  - id: user.b\n    verdict: deny\n    reason: second\n")
	doc, err := RuleDocFrom(raw, "user.b")
	if err != nil || doc.Reason != "second" || strings.Contains(doc.YAML, "user.a") {
		t.Fatalf("%+v %v", doc, err)
	}
	a, _ := RuleDocFrom(raw, "user.a")
	if len(a.Examples.Match) != 1 || a.Examples.NotMatch[0] != "two" {
		t.Errorf("examples: %+v", a.Examples)
	}
	for _, bad := range []string{"", "- a\n- b\n", "rules: nope\n", ":\t:"} {
		if _, err := RuleDocFrom([]byte(bad), "x"); err == nil {
			t.Errorf("%q gave a rule", bad)
		}
	}
}
