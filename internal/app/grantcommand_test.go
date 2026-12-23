package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/grant"
)

func commandRig(t *testing.T) *grantRig {
	t.Helper()
	r := newGrantRig(t)
	ac, err := approval.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	r.svc.RuleOK = ac.ReleaseEligible
	r.svc.Scope.IsDir = func(p string) bool { return p == "/work/proj" }
	return r
}

func TestPrepareCommandChecksEverything(t *testing.T) {
	r := commandRig(t)
	ok := CommandGrantRequest{Project: "/work/proj", Pattern: "Bash journalctl -u nginx", Rule: "network.remote-copy"}
	plan, err := r.svc.PrepareCommand(ok)
	if err != nil || plan.Kind != grant.KindCommand || plan.TTL != 2*time.Hour || plan.Rule != "network.remote-copy" || len(plan.Globs) != 0 {
		t.Fatalf("plan = %+v, err = %v", plan, err)
	}
	tests := []struct {
		name string
		mod  func(*CommandGrantRequest)
		as   func(error) bool
	}{
		{"guard rule", func(q *CommandGrantRequest) { q.Rule = "selfprotect.guard-file-write" }, isErr[*GrantRuleError]},
		{"secret rule", func(q *CommandGrantRequest) { q.Rule = "secrets.read-env" }, isErr[*GrantRuleError]},
		{"no rule", func(q *CommandGrantRequest) { q.Rule = "" }, func(e error) bool { return errors.Is(e, ErrGrantNoRule) }},
		{"metacharacter", func(q *CommandGrantRequest) { q.Pattern = "Bash ls; rm x" }, isErr[*grant.PatternError]},
		{"carrier", func(q *CommandGrantRequest) { q.Pattern = "Bash ssh host <arg>" }, isErr[*grant.PatternError]},
		{"too long a lifetime", func(q *CommandGrantRequest) { q.TTL = 100 * time.Hour }, isErr[*grant.ExpiryError]},
		{"missing project", func(q *CommandGrantRequest) { q.Project = "/nope" }, isErr[*grant.ScopeError]},
		{"home", func(q *CommandGrantRequest) { q.Project = "/home/u" }, isErr[*grant.ScopeError]},
	}
	for _, tc := range tests {
		q := ok
		tc.mod(&q)
		if _, err := r.svc.PrepareCommand(q); err == nil || !tc.as(err) {
			t.Errorf("%s: err = %v", tc.name, err)
		}
	}
	r.svc.RuleOK = nil
	if _, err := r.svc.PrepareCommand(ok); !isErr[*GrantRuleError](err) {
		t.Errorf("a service without a rule check created a plan: %v", err)
	}
}

func isErr[T error](err error) bool {
	var target T
	return errors.As(err, &target)
}

func TestForeverCommandGrantNeedsBothAnswersAndATerminal(t *testing.T) {
	req := CommandGrantRequest{Project: "/work/proj", Pattern: "Bash journalctl -u nginx", Rule: "network.remote-copy", Forever: true}
	tests := []struct {
		name string
		p    *fakePrompter
		want error
	}{
		{"both answers", &fakePrompter{tty: true, answers: []string{"y", "/work/proj"}}, nil},
		{"no terminal", &fakePrompter{}, ErrGrantNeedsTerminal},
		{"first no", &fakePrompter{tty: true, answers: []string{"n"}}, ErrGrantNotConfirmed},
		{"second is a word", &fakePrompter{tty: true, answers: []string{"y", "forever"}}, ErrGrantNotConfirmed},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := commandRig(t)
			plan, err := r.svc.PrepareCommand(req)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := r.svc.Commit(plan); !errors.Is(err, ErrGrantNotConfirmed) {
				t.Fatalf("an unconfirmed forever grant was stored: %v", err)
			}
			confirmed, err := r.svc.ConfirmForever(plan, tc.p)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if tc.want != nil {
				return
			}
			if !strings.Contains(tc.p.asked[0], "Bash journalctl -u nginx") || !strings.Contains(tc.p.asked[0], "network.remote-copy") {
				t.Errorf("first question: %q", tc.p.asked[0])
			}
			g, err := r.svc.Commit(confirmed)
			if err != nil || !g.Forever || !g.IsCommand() {
				t.Fatalf("grant %+v, err %v", g, err)
			}
			if len(r.audit.entries) != 1 || !strings.HasPrefix(r.audit.entries[0].Reason, "created:"+g.ID) {
				t.Errorf("audit = %+v", r.audit.entries)
			}
		})
	}
}

func TestCommandGrantUseIsAuditedWithoutTheCommand(t *testing.T) {
	r := commandRig(t)
	r.svc.RecordUse(GrantUse{Grant: "ab12cd34", Rule: "network.remote-copy", PathSHA256: "h"})
	e := r.audit.entries[0]
	if e.Event != "grant" || e.Reason != "used:ab12cd34" || e.Rule != "network.remote-copy" {
		t.Errorf("entry = %+v", e)
	}
}
