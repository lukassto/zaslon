package approval

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func learnedFixture(t *testing.T) (*Store, Config, NewApproval, Learned) {
	t.Helper()
	c := mustConfig(t)
	st := Open(&memFS{files: map[string][]byte{}}, "/s/approvals.json", c)
	n := NewApproval{Scope: Scope{Kind: KindRule, Value: "git.force-push"}, Shape: "Bash git push --force origin <arg>", Project: Project{Path: "/work/proj"}}
	return st, c, n, Learned{Suggestion: "ab12cd34", Basis: "1.0.0|-", Evidence: Evidence{Runs: 4, Days: 3, First: "2026-11-20T00:00:00Z", Last: "2026-11-30T00:00:00Z"}}
}

func TestLearnedLifetimeBounds(t *testing.T) {
	st, c, n, l := learnedFixture(t)
	a, err := st.AddLearned(n, l, t0)
	if err != nil {
		t.Fatal(err)
	}
	if want := t0.Add(14 * 24 * time.Hour).Format(time.RFC3339); a.Expires != want || a.Kind != KindLearned || a.Suggestion != "ab12cd34" || a.Evidence.Runs != 4 {
		t.Errorf("approval = %+v, want expiry %s", a, want)
	}
	if c.LearnedExpiry.Max != 30*24*time.Hour || c.Expiry.Max != 24*time.Hour {
		t.Errorf("limits = %+v %+v", c.LearnedExpiry, c.Expiry)
	}
	tests := []struct {
		ttl time.Duration
		ok  bool
	}{{0, true}, {time.Minute, true}, {30 * 24 * time.Hour, true}, {30*24*time.Hour + time.Second, false}, {time.Second, false}, {-time.Hour, false}}
	for _, tt := range tests {
		n.TTL = tt.ttl
		if _, err := st.AddLearned(n, l, t0); (err == nil) != tt.ok {
			t.Errorf("ttl %s: err = %v", tt.ttl, err)
		}
	}
	// The learned maximum does not leak into typed approvals.
	n.TTL = 48 * time.Hour
	if _, err := st.Add(n, t0); err == nil {
		t.Error("a typed approval got the learned lifetime")
	}
}

func TestLearnedNeedsEvidenceFieldsAndEligibleRule(t *testing.T) {
	st, _, n, l := learnedFixture(t)
	for _, bad := range []Learned{{Basis: "b"}, {Suggestion: "s"}, {}} {
		if _, err := st.AddLearned(n, bad, t0); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	for _, rule := range []string{"selfprotect.guard-file-write", "canary.read", "failclosed.parse", "zaslon.setup", "nopack"} {
		n.Scope.Value = rule
		if _, err := st.AddLearned(n, l, t0); err == nil {
			t.Errorf("a learned approval for %s was stored", rule)
		}
	}
}

func TestLearnedIsIgnoredWhenTheBasisChanges(t *testing.T) {
	st, c, n, l := learnedFixture(t)
	if _, err := st.AddLearned(n, l, t0); err != nil {
		t.Fatal(err)
	}
	list, _ := st.List()
	q := Query{Rule: "git.force-push", Shape: n.Shape, Project: "/work/proj", Now: t0.Add(time.Hour), Basis: "1.0.0|-"}
	if _, ok := c.Match(list, q); !ok {
		t.Fatal("no match under the same basis")
	}
	for name, basis := range map[string]string{"new release": "1.1.0|-", "new bundle": "1.0.0|2.0.0", "unknown": ""} {
		q.Basis = basis
		if _, ok := c.Match(list, q); ok {
			t.Errorf("%s: a learned approval matched under another basis", name)
		}
	}
	// A typed approval does not depend on the basis.
	if _, err := st.Add(n, t0); err != nil {
		t.Fatal(err)
	}
	list, _ = st.List()
	q.Basis, q.Now = "", t0.Add(30*time.Minute)
	if _, ok := c.Match(list, q); !ok {
		t.Error("a typed approval needs no basis")
	}
}

func TestLearnedNeverMatchesAnotherRuleShapeProjectOrAfterExpiry(t *testing.T) {
	st, c, n, l := learnedFixture(t)
	if _, err := st.AddLearned(n, l, t0); err != nil {
		t.Fatal(err)
	}
	list, _ := st.List()
	base := Query{Rule: "git.force-push", Shape: n.Shape, Project: "/work/proj", Now: t0.Add(time.Hour), Basis: l.Basis}
	for name, mod := range map[string]func(*Query){
		"rule": func(q *Query) { q.Rule = "git.reset-hard" }, "shape": func(q *Query) { q.Shape = "Bash git push <arg>" },
		"project": func(q *Query) { q.Project = "/other" }, "expired": func(q *Query) { q.Now = t0.Add(15 * 24 * time.Hour) },
		"zero time": func(q *Query) { q.Now = time.Time{} },
	} {
		q := base
		mod(&q)
		if _, ok := c.Match(list, q); ok {
			t.Errorf("matched despite another %s", name)
		}
	}
}

func TestLearnedCannotBeExtendedAndRevokes(t *testing.T) {
	st, _, n, l := learnedFixture(t)
	a, err := st.AddLearned(n, l, t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Extend(a.ID, time.Hour, t0); !errors.Is(err, ErrLearnedExtend) {
		t.Errorf("extend: %v", err)
	}
	if err := st.Revoke(a.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := st.List(); len(list) != 0 {
		t.Errorf("list = %+v", list)
	}
}

func TestLearnedConfigIsValidated(t *testing.T) {
	c := mustConfig(t)
	for name, mod := range map[string]func(*Config){
		"default below min": func(c *Config) { c.LearnedExpiry.Default = time.Second },
		"max below default": func(c *Config) { c.LearnedExpiry.Max = c.LearnedExpiry.Default - time.Hour },
	} {
		bad := c
		mod(&bad)
		if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "learned_expiry") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
