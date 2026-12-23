package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/grant"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

const (
	cgRule    = "network.remote-copy"
	cgShape   = "Bash rsync -av <path> <path>"
	cgCommand = `rsync -av dist/ deploy@example.com:/var/www/`
	cgDoc     = `{"hook_event_name":"PreToolUse","session_id":"s","tool_use_id":"tu-1","cwd":"/work/proj","tool_name":"Bash","tool_input":{"command":"` + cgCommand + `"}}`
)

var cgNow = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)

// cgFootJudge is a judge that reports a footprint, as the real engine does.
type cgFootJudge struct {
	*fakeJudge
	foot policy.Footprint
}

func (j *cgFootJudge) Footprint(policy.Call) policy.Footprint { return j.foot }

type cgRig struct {
	*rig
	store *grant.Store
	cg    *CommandGrants
	uses  []GrantUse
	judge *cgFootJudge
	tt    *testing.T
}

// newCGRig is a rig whose judge asks for cgRule and that holds no grant yet.
func newCGRig(t *testing.T) *cgRig {
	t.Helper()
	r := &cgRig{rig: newRig(t), tt: t}
	gc, err := grant.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	ac, err := approval.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	r.store = grant.Open(&grantMem{files: map[string][]byte{}}, "/state/grants.json", gc)
	r.cg = &CommandGrants{
		Enabled: true, Config: gc, Rules: ac, Source: r.store, Shaper: approval.NewShaper(ac),
		Now: func() time.Time { return cgNow }, OnUse: func(u GrantUse) { r.uses = append(r.uses, u) },
		OnError: func(err error) { r.errs = append(r.errs, err) },
	}
	r.judge = &cgFootJudge{fakeJudge: r.rig.judge}
	r.ev.d.Judge = r.judge
	r.ev.d.CommandGrants = r.cg
	r.judge.d = policy.Decision{Verdict: policy.Ask, RuleID: cgRule, Reason: "copies files"}
	return r
}

func (r *cgRig) grant(t *testing.T, mod func(*grant.NewCommand)) grant.Grant {
	t.Helper()
	n := grant.NewCommand{Project: grant.Scope{Dir: "/work/proj"}, Pattern: cgShape, Rule: cgRule, TTL: time.Hour}
	if mod != nil {
		mod(&n)
	}
	g, err := r.store.AddCommand(n, cgNow)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func (r *cgRig) verdict(doc string) string {
	return r.ev.PreToolUse(context.Background(), input(r.tt, doc)).Verdict
}

func TestCommandGrantLowersAnAskAndIsAudited(t *testing.T) {
	for _, tc := range []struct {
		name string
		mod  func(*grant.NewCommand)
	}{
		{"shape", nil},
		{"exact", func(n *grant.NewCommand) { n.Pattern, n.Exact = cgCommand, true }},
		{"forever", func(n *grant.NewCommand) { n.Forever = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newCGRig(t)
			g := r.grant(t, tc.mod)
			if got := r.verdict(cgDoc); got != "allow" {
				t.Fatalf("verdict = %q", got)
			}
			if len(r.uses) != 1 || r.uses[0].Grant != g.ID || r.uses[0].Rule != cgRule {
				t.Errorf("uses = %+v", r.uses)
			}
			if e := r.audit.entries[0]; e.Verdict != "allow" || e.Rule != cgRule || e.Reason != "used:"+g.ID {
				t.Errorf("audit entry = %+v", e)
			}
			if len(r.notify.got) != 0 {
				t.Error("a human was notified of a granted call")
			}
		})
	}
}

func TestCommandGrantNeverApplies(t *testing.T) {
	const subagent = `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/work/proj","agent_id":"a1","agent_type":"x","tool_name":"Bash","tool_input":{"command":"` + cgCommand + `"}}`
	const otherCwd = `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/elsewhere","tool_name":"Bash","tool_input":{"command":"` + cgCommand + `"}}`
	const otherCommand = `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/work/proj","tool_name":"Bash","tool_input":{"command":"rsync -av dist/ deploy@example.com:/var/www/ --delete"}}`
	const readTool = `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/work/proj","tool_name":"Read","tool_input":{"file_path":"/work/proj/a"}}`
	tests := []struct {
		name  string
		doc   string
		setup func(*cgRig)
		want  string
	}{
		{"setting off", cgDoc, func(r *cgRig) { r.cg.Enabled = false }, "ask"},
		{"no grant service", cgDoc, func(r *cgRig) { r.ev.d.CommandGrants = nil }, "ask"},
		{"a deny stays a deny", cgDoc, func(r *cgRig) { r.judge.d.Verdict = policy.Deny }, "deny"},
		{"an allow stays an allow", cgDoc, func(r *cgRig) { r.judge.d.Verdict = policy.Allow }, "allow"},
		{"locked rule", cgDoc, func(r *cgRig) { r.judge.d.Locked = true }, "ask"},
		{"selfprotect rule", cgDoc, func(r *cgRig) { r.judge.d.RuleID = "selfprotect.guard-file-write" }, "ask"},
		{"selfdisable rule", cgDoc, func(r *cgRig) { r.judge.d.RuleID = "selfdisable.hooks" }, "ask"},
		{"canary rule", cgDoc, func(r *cgRig) { r.judge.d.RuleID = "canary.read" }, "ask"},
		{"failclosed rule", cgDoc, func(r *cgRig) { r.judge.d.RuleID = "failclosed.parse" }, "ask"},
		{"secret rule", cgDoc, func(r *cgRig) { r.judge.d.RuleID = "secrets.read-env" }, "ask"},
		{"egress rule of the engine", cgDoc, func(r *cgRig) { r.judge.d.RuleID = ruleSessionSecretEgress }, "ask"},
		{"answer of the engine", cgDoc, func(r *cgRig) { r.judge.d.RuleID = "engine.internal" }, "ask"},
		{"credential rule", cgDoc, func(r *cgRig) { r.judge.d.RuleID = "cloud.aws-secret-read" }, "ask"},
		{"tainted session", cgDoc, func(r *cgRig) { r.taint.st = taint.State{Tainted: true, Tier: taint.TierUntrusted} }, "ask"},
		{"escalated by taint", cgDoc, func(r *cgRig) {
			r.judge.d.Trace = []policy.Step{{RuleID: policy.RuleTaintGate, Matched: true, Verdict: policy.Ask}}
		}, "ask"},
		{"subagent", subagent, nil, "ask"},
		{"working directory outside the project", otherCwd, nil, "ask"},
		{"other command", otherCommand, nil, "ask"},
		{"not a shell tool", readTool, nil, "ask"},
		{"a call that may reach the guard", cgDoc, func(r *cgRig) { r.judge.foot = policy.Footprint{GuardRule: true} }, "ask"},
		{"a command that names the guard", cgDoc, func(r *cgRig) { r.judge.foot = policy.Footprint{Commands: []string{"zaslon"}} }, "ask"},
		{"inline code", cgDoc, func(r *cgRig) { r.judge.foot = policy.Footprint{InlineCode: true} }, "ask"},
		{"a judge without footprint", cgDoc, func(r *cgRig) { r.ev.d.Judge = r.rig.judge }, "ask"},
		{"unreadable file", cgDoc, func(r *cgRig) { r.cg.Source = fakeGrantSource{err: errors.New("corrupt")} }, "ask"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newCGRig(t)
			r.grant(t, nil)
			if tc.setup != nil {
				tc.setup(r)
			}
			if got := r.verdict(tc.doc); got != tc.want {
				t.Errorf("verdict = %q, want %q", got, tc.want)
			}
			if len(r.uses) != 0 {
				t.Errorf("a use was recorded: %+v", r.uses)
			}
		})
	}
}

type fakeGrantSource struct {
	list []grant.Grant
	err  error
}

func (f fakeGrantSource) List() ([]grant.Grant, error) { return f.list, f.err }

func TestCommandGrantScopes(t *testing.T) {
	tests := []struct {
		name string
		mod  func(*grant.NewCommand)
		now  time.Duration
		rule string
		want string
	}{
		{"in force", nil, time.Minute, "", "allow"},
		{"expired", nil, 2 * time.Hour, "", "ask"},
		{"other project", func(n *grant.NewCommand) { n.Project = grant.Scope{Dir: "/work/other"} }, 0, "", "ask"},
		{"other rule", func(n *grant.NewCommand) { n.Rule = "network.upload-file" }, 0, "", "ask"},
		{"other shape", func(n *grant.NewCommand) { n.Pattern = "Bash rsync -av <path>" }, 0, "", "ask"},
		{"exact text differs", func(n *grant.NewCommand) { n.Pattern, n.Exact = "rsync -av dist/ deploy@example.com:/srv/", true }, 0, "", "ask"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newCGRig(t)
			r.grant(t, tc.mod)
			r.cg.Now = func() time.Time { return cgNow.Add(tc.now) }
			if got := r.verdict(cgDoc); got != tc.want {
				t.Errorf("verdict = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPathGrantsDoNotLowerACommandAndCommandGrantsDoNotRelaxAPath(t *testing.T) {
	r := newCGRig(t)
	if _, err := r.store.Add(grant.New{Scope: grant.Scope{Dir: "/work/proj"}, Globs: []string{"AGENTS.md"}}, cgNow); err != nil {
		t.Fatal(err)
	}
	if got := r.verdict(cgDoc); got != "ask" {
		t.Errorf("a path grant lowered a command: %q", got)
	}
	r.grant(t, nil)
	gc := r.cg.Config
	list, _ := r.store.List()
	for _, rule := range []string{cgRule, "persistence.config-file-write"} {
		if g, ok := gc.Match(list, rule, []string{"/work/proj/AGENTS.md"}, false, cgNow); ok && g.IsCommand() {
			t.Errorf("%s: a command grant relaxed a path write", rule)
		}
	}
}

func TestApprovalsGoFirstAndTheGrantIsNotUsed(t *testing.T) {
	r := newCGRig(t)
	r.grant(t, nil)
	ac, _ := approval.DefaultConfig()
	a := approval.Approval{
		ID: "abc12345", Scope: approval.Scope{Kind: approval.KindRule, Value: cgRule}, Shape: cgShape,
		Project: approval.Project{Path: "/work/proj"}, Created: cgNow.Format(time.RFC3339), Expires: cgNow.Add(time.Hour).Format(time.RFC3339),
	}
	r.ev.d.Approvals = &Approvals{Config: ac, Source: fakeApprovals{list: []approval.Approval{a}}, Shaper: approval.NewShaper(ac), Now: func() time.Time { return cgNow }}
	if got := r.verdict(cgDoc); got != "allow" || len(r.uses) != 0 {
		t.Errorf("verdict %q, uses %v", got, r.uses)
	}
}
