package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

type fakeApprovals struct {
	list []approval.Approval
	err  error
}

func (f fakeApprovals) List() ([]approval.Approval, error) { return f.list, f.err }

var apprNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

const forcePush = `{"hook_event_name":"PreToolUse","session_id":"s","tool_use_id":"tu-1","cwd":"/work/proj","tool_name":"Bash","tool_input":{"command":"git push --force origin main"}}`

// forcePushSubagent is forcePush from a subagent. The twin in the test of the
// approval is forcePush from the main session.
const forcePushSubagent = `{"hook_event_name":"PreToolUse","session_id":"s","tool_use_id":"tu-1","cwd":"/work/proj","agent_id":"a1","agent_type":"implementer","tool_name":"Bash","tool_input":{"command":"git push --force origin main"}}`

// approvalRig is a rig whose judge asks for rule and that holds one approval.
func approvalRig(t *testing.T, rule string, mod func(*approval.Approval)) *rig {
	t.Helper()
	r := newRig(t)
	ac, err := approval.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	a := approval.Approval{
		ID: "abc12345", Scope: approval.Scope{Kind: approval.KindRule, Value: rule},
		Shape: "Bash git push --force origin <arg>", Project: approval.Project{Path: "/work/proj"},
		Created: apprNow.Format(time.RFC3339), Expires: apprNow.Add(time.Hour).Format(time.RFC3339),
	}
	if mod != nil {
		mod(&a)
	}
	r.ev.d.Approvals = &Approvals{
		Config: ac, Source: fakeApprovals{list: []approval.Approval{a}}, Shaper: approval.NewShaper(ac),
		Now: func() time.Time { return apprNow },
	}
	r.judge.d = policy.Decision{Verdict: policy.Ask, RuleID: rule, Reason: "force push"}
	return r
}

func TestApprovalLowersAskToAllowAndIsAudited(t *testing.T) {
	r := approvalRig(t, "git.force-push", nil)
	d := r.ev.PreToolUse(context.Background(), input(t, forcePush))
	if d.Verdict != "allow" || d.RuleID != "git.force-push" {
		t.Errorf("decision = %+v", d)
	}
	if len(r.notify.got) != 0 {
		t.Error("a human was notified of an approved call")
	}
	e := r.audit.entries[0]
	if e.Verdict != "allow" || e.Rule != "git.force-push" || e.Approval != "abc12345" || e.ToolUse != "tu-1" || e.Project != "/work/proj" || e.Shape != "Bash git push --force origin <arg>" {
		t.Errorf("audit entry = %+v", e)
	}
}

func TestApprovalNeverApplies(t *testing.T) {
	tests := []struct {
		name string
		rule string
		mod  func(*approval.Approval)
		st   taint.State
		d    policy.Verdict
		doc  string
	}{
		{"expired", "git.force-push", func(a *approval.Approval) { a.Expires = apprNow.Add(-time.Second).Format(time.RFC3339) }, taint.State{}, policy.Ask, forcePush},
		{"tainted session", "git.force-push", nil, taint.State{Tainted: true, Tier: taint.TierUntrusted}, policy.Ask, forcePush},
		{"other project", "git.force-push", func(a *approval.Approval) { a.Project.Path = "/elsewhere" }, taint.State{}, policy.Ask, forcePush},
		{"other shape", "git.force-push", func(a *approval.Approval) { a.Shape = "Bash git push <arg>" }, taint.State{}, policy.Ask, forcePush},
		{"subagent", "git.force-push", nil, taint.State{}, policy.Ask, forcePushSubagent},
		{"deny stays deny", "git.force-push", nil, taint.State{}, policy.Deny, forcePush},
		{"guard rule", "selfprotect.guard-files", nil, taint.State{}, policy.Ask, forcePush},
		{"canary rule", "canary.read", nil, taint.State{}, policy.Ask, forcePush},
		{"fail closed rule", "failclosed.parse", nil, taint.State{}, policy.Ask, forcePush},
		{
			"compound command has no shape", "git.force-push", nil,
			taint.State{},
			policy.Ask,
			`{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/work/proj","tool_name":"Bash","tool_input":{"command":"git push --force origin main; rm -rf x"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := approvalRig(t, tt.rule, tt.mod)
			r.judge.d.Verdict = tt.d
			r.taint.st = tt.st
			got := r.ev.PreToolUse(context.Background(), input(t, tt.doc))
			if got.Verdict != string(tt.d) {
				t.Errorf("verdict = %q, want %q", got.Verdict, tt.d)
			}
			if r.audit.entries[0].Approval != "" {
				t.Error("the entry names an approval")
			}
		})
	}
}

func TestApprovalSourceFailureKeepsTheAsk(t *testing.T) {
	r := approvalRig(t, "git.force-push", nil)
	r.ev.d.Approvals.Source = fakeApprovals{err: errors.New("corrupt")}
	if got := r.ev.PreToolUse(context.Background(), input(t, forcePush)); got.Verdict != "ask" || len(r.errs) != 1 {
		t.Errorf("verdict %q, errors %v", got.Verdict, r.errs)
	}
}

func TestAskIsRecordedWithShapeForLearning(t *testing.T) {
	r := approvalRig(t, "git.force-push", func(a *approval.Approval) { a.Project.Path = "/elsewhere" })
	r.taint.st = taint.State{Tainted: true, Tier: taint.TierSemi}
	r.ev.PreToolUse(context.Background(), input(t, forcePush))
	e := r.audit.entries[0]
	if e.Verdict != "ask" || e.Shape != "Bash git push --force origin <arg>" || !e.Tainted || e.ToolUse != "tu-1" {
		t.Errorf("entry = %+v", e)
	}
}

func TestPostRecordsThatTheToolRan(t *testing.T) {
	r := newRig(t)
	doc := `{"hook_event_name":"PostToolUse","session_id":"s","tool_use_id":"tu-1","cwd":"/w","tool_name":"Bash","tool_input":{"command":"ls"},"tool_response":{"stdout":"ok","stderr":"","interrupted":false,"isImage":false}}`
	r.ev.Post(context.Background(), input(t, doc))
	if len(r.audit.entries) != 1 || r.audit.entries[0].Event != "post" || r.audit.entries[0].Reason != "ran" || r.audit.entries[0].ToolUse != "tu-1" || r.audit.entries[0].Tool != "" || r.audit.entries[0].ZaslonVersion != "" {
		t.Errorf("entries = %+v", r.audit.entries)
	}
}
