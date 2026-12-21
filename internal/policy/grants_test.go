package policy

import (
	"slices"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

// fakeGrants covers a write to every path below a prefix, for the rules it
// lists, and records what it was asked. A rule with a suffix is covered for
// the paths that end in it only, like a rule with only_paths in a grant.
type fakeGrants struct {
	prefix string
	rules  map[string]string
	asked  []string
}

func (f *fakeGrants) Covers(rule string, forms []string, _ bool) bool {
	f.asked = append(f.asked, rule)
	suffix, listed := f.rules[rule]
	if !listed || len(forms) == 0 {
		return false
	}
	for _, p := range forms {
		if !strings.HasPrefix(p, f.prefix) || !strings.HasSuffix(p, suffix) {
			return false
		}
	}
	return true
}

func grantEngine(t *testing.T, g GrantChecker) *Engine {
	t.Helper()
	return newEngine(t, Options{Home: testHome, Grants: g})
}

func TestGrantRelaxesOnlyTheRuleItNamesForACoveredWrite(t *testing.T) {
	skipOnWindows(t, "the fixture paths are Unix paths")
	g := &fakeGrants{prefix: "/work/proj/", rules: map[string]string{"persistence.config-file-write": "", "selfprotect.guard-file-write": "AGENTS.md"}}
	e := grantEngine(t, g)
	plain := grantEngine(t, nil)
	tests := []struct {
		name          string
		call          Call
		with, without Verdict
		rule          string
	}{
		{"husky hook by Write", file("Write", true, "/work/proj/.husky/pre-commit"), Allow, Ask, "persistence.config-file-write"},
		{"husky hook by sed", bash("sed -i 's/a/b/' .husky/pre-commit"), Allow, Ask, "persistence.config-file-write"},
		{"husky hook by redirect", bash("echo x >> .husky/pre-commit"), Allow, Ask, "persistence.config-file-write"},
		{"instruction file by Edit", file("Edit", true, "/work/proj/AGENTS.md"), Allow, Deny, "selfprotect.guard-file-write"},
		{"instruction file by sed", bash("sed -i 's/a/b/' AGENTS.md"), Allow, Deny, "selfprotect.guard-file-write"},
		{"path outside the grant", file("Write", true, "/work/other/.husky/pre-commit"), Ask, Ask, "persistence.config-file-write"},
		{"a read is not a write", file("Read", false, "/work/proj/.husky/pre-commit"), Allow, Allow, "default.allow"},
		{"settings of the host stay denied", file("Write", true, "/work/proj/.claude/settings.json"), Deny, Deny, "selfprotect.guard-file-write"},
		{"zaslon policy stays denied", file("Write", true, "/work/proj/.zaslon/policy.yml"), Deny, Deny, "selfprotect.guard-file-write"},
		{"one covered and one not", bash("echo x > AGENTS.md && echo y > ~/.zshrc"), Deny, Deny, "selfprotect.shell-rc-write"},
		{"git hook stays denied", file("Write", true, "/work/proj/.git/hooks/pre-commit"), Deny, Deny, "selfprotect.git-hook-write"},
	}
	for _, tc := range tests {
		got := e.Evaluate(tc.call, taint.State{})
		if got.Verdict != tc.with || got.RuleID != tc.rule && tc.with != Allow {
			t.Errorf("%s: with grant %s by %s, want %s", tc.name, got.Verdict, got.RuleID, tc.with)
		}
		if base := plain.Evaluate(tc.call, taint.State{}); base.Verdict != tc.without {
			t.Errorf("%s: without grant %s by %s, want %s", tc.name, base.Verdict, base.RuleID, tc.without)
		}
	}
}

func TestGrantCheckerIsAskedOnlyForAHitOfAWriteRule(t *testing.T) {
	g := &fakeGrants{prefix: "/", rules: map[string]string{}}
	e := grantEngine(t, g)
	e.Evaluate(file("Write", true, "/work/proj/src/main.go"), taint.State{})
	e.Evaluate(file("Read", false, "/work/proj/.husky/pre-commit"), taint.State{})
	if len(g.asked) != 0 {
		t.Errorf("the checker was asked without a hit of a write: %v", g.asked)
	}
	e.Evaluate(file("Write", true, "/work/proj/.husky/pre-commit"), taint.State{})
	if !slices.Contains(g.asked, "persistence.config-file-write") {
		t.Errorf("the checker was not asked about the rule that matched: %v", g.asked)
	}
}

func TestGrantNeverActsInATaintedSession(t *testing.T) {
	skipOnWindows(t, "the fixture paths are Unix paths")
	g := &fakeGrants{prefix: "/work/proj/", rules: map[string]string{"persistence.config-file-write": "", "selfprotect.guard-file-write": "AGENTS.md"}}
	e := grantEngine(t, g)
	for _, c := range []Call{file("Write", true, "/work/proj/.husky/pre-commit"), file("Edit", true, "/work/proj/AGENTS.md")} {
		if got := e.Evaluate(c, untrusted()); got.Verdict == Allow {
			t.Errorf("%v: a tainted session was relaxed by a grant: %s %s", c.Paths, got.Verdict, got.RuleID)
		}
	}
	if len(g.asked) != 0 {
		t.Errorf("the checker was asked in a tainted session: %v", g.asked)
	}
}

func TestGrantKeepsTheFootprintOfAnUncoveredGuardWrite(t *testing.T) {
	skipOnWindows(t, "the fixture paths are Unix paths")
	g := &fakeGrants{prefix: "/work/proj/", rules: map[string]string{"selfprotect.guard-file-write": "AGENTS.md"}}
	e := grantEngine(t, g)
	// A write that no grant covers still counts as a call that reaches the guard.
	if fp := e.Footprint(file("Write", true, "/work/proj/.claude/settings.json")); !fp.GuardRule {
		t.Error("the settings write no longer counts as a guard rule")
	}
	if fp := e.Footprint(file("Write", true, "/work/proj/AGENTS.md")); fp.GuardRule {
		t.Error("a granted instruction file write still counts as a guard rule")
	}
}
