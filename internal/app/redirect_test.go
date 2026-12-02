package app

import (
	"context"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

const (
	redirectOriginal  = "git reset --hard"
	redirectRewritten = "git stash push -u"
)

// redirectJudge answers the original command with its decision and every other
// command with later. It also implements RedirectSource with a fixed rewrite.
type redirectJudge struct {
	first, later policy.Decision
	rewriteErr   error
	seen         []string
}

func (j *redirectJudge) Evaluate(c policy.Call, _ taint.State) policy.Decision {
	j.seen = append(j.seen, c.Command)
	if c.Command == redirectOriginal {
		return j.first
	}
	return j.later
}

func (j *redirectJudge) Explain(c policy.Call, st taint.State) policy.Decision {
	return j.Evaluate(c, st)
}

func (j *redirectJudge) RedirectSpec(string) (policy.RedirectSpec, bool) {
	return policy.RedirectSpec{Note: "stashed"}, true
}

func (j *redirectJudge) Rewrite(string, policy.Call, policy.RedirectEnv) (policy.Rewrite, error) {
	if j.rewriteErr != nil {
		return policy.Rewrite{}, j.rewriteErr
	}
	return policy.Rewrite{Command: redirectRewritten, Original: "git reset --hard", Rewritten: "git stash push -u"}, nil
}

func redirectRig(t *testing.T, j *redirectJudge, r Redirect) *rig {
	t.Helper()
	rg := newRig(t)
	rd, err := NewRedirect(r)
	if err != nil {
		t.Fatal(err)
	}
	rd.Now = func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }
	rd.TrashDir = ".zaslon-trash"
	rg.ev.d.Judge = j
	rg.ev.d.Redirect = rd
	return rg
}

func askDecision(rule string) policy.Decision {
	return policy.Decision{Verdict: policy.Ask, RuleID: rule, RedirectRule: rule, Reason: "throws work away"}
}

func preBash(t *testing.T, cmd string) hook.Input {
	t.Helper()
	return input(t, `{"hook_event_name":"PreToolUse","session_id":"s1","cwd":"/work/proj","tool_name":"Bash","tool_input":{"command":"`+cmd+`","description":"keep me"}}`)
}

func TestRedirectGating(t *testing.T) {
	on := Redirect{Enabled: true, Rules: []string{"git.*"}}
	tests := []struct {
		name    string
		judge   redirectJudge
		cfg     Redirect
		taint   taint.State
		want    bool
		verdict string
	}{
		{"ask is rewritten and stays an ask", redirectJudge{first: askDecision("git.reset-hard"), later: policy.Decision{Verdict: policy.Allow}}, on, taint.State{}, true, "ask"},
		{"auto run answers allow", redirectJudge{first: askDecision("git.reset-hard"), later: policy.Decision{Verdict: policy.Allow}}, Redirect{Enabled: true, Rules: []string{"git.reset-hard"}, AutoRun: true}, taint.State{}, true, "allow"},
		{"an allow that only carries a redirect", redirectJudge{first: policy.Decision{Verdict: policy.Allow, RuleID: "default.allow", RedirectRule: "git.force-push-feature"}, later: policy.Decision{Verdict: policy.Allow}}, on, taint.State{}, true, ""},
		{"off by default", redirectJudge{first: askDecision("git.reset-hard"), later: policy.Decision{Verdict: policy.Allow}}, Redirect{Rules: []string{"git.*"}}, taint.State{}, false, "ask"},
		{"rule not listed", redirectJudge{first: askDecision("git.reset-hard"), later: policy.Decision{Verdict: policy.Allow}}, Redirect{Enabled: true, Rules: []string{"privilege.*"}}, taint.State{}, false, "ask"},
		{"empty list means none", redirectJudge{first: askDecision("git.reset-hard"), later: policy.Decision{Verdict: policy.Allow}}, Redirect{Enabled: true}, taint.State{}, false, "ask"},
		{"tainted session", redirectJudge{first: askDecision("git.reset-hard"), later: policy.Decision{Verdict: policy.Allow}}, on, taint.State{Tainted: true, Tier: taint.TierUntrusted}, false, "ask"},
		{"deny is never rewritten", redirectJudge{first: policy.Decision{Verdict: policy.Deny, RuleID: "git.reset-hard", RedirectRule: "git.reset-hard"}, later: policy.Decision{Verdict: policy.Allow}}, on, taint.State{}, false, "deny"},
		{"selfprotect is never rewritten", redirectJudge{first: askDecision("selfprotect.config"), later: policy.Decision{Verdict: policy.Allow}}, Redirect{Enabled: true, Rules: []string{"selfprotect.config"}}, taint.State{}, false, "ask"},
		{"canary is never rewritten", redirectJudge{first: askDecision("canary.read"), later: policy.Decision{Verdict: policy.Allow}}, Redirect{Enabled: true, Rules: []string{"canary.*"}}, taint.State{}, false, "ask"},
		{"failclosed is never rewritten", redirectJudge{first: askDecision("failclosed.dynamic"), later: policy.Decision{Verdict: policy.Allow}}, Redirect{Enabled: true, Rules: []string{"failclosed.dynamic"}}, taint.State{}, false, "ask"},
		{"a verdict that context escalation raised is not rewritten", redirectJudge{first: policy.Decision{Verdict: policy.Ask, RuleID: "git.reset-hard", RedirectRule: "git.reset-hard", Facts: []policy.ContextFact{{}}}, later: policy.Decision{Verdict: policy.Allow}}, on, taint.State{}, false, "ask"},
		{"a verdict another guard replaced is not rewritten", redirectJudge{first: policy.Decision{Verdict: policy.Ask, RuleID: "mcp.other", RedirectRule: "git.reset-hard"}, later: policy.Decision{Verdict: policy.Allow}}, on, taint.State{}, false, "ask"},
		{"the rewritten command must be an allow", redirectJudge{first: askDecision("git.reset-hard"), later: policy.Decision{Verdict: policy.Ask, RuleID: "x.y"}}, on, taint.State{}, false, "ask"},
		{"the rewritten command must not be denied", redirectJudge{first: askDecision("git.reset-hard"), later: policy.Decision{Verdict: policy.Deny, RuleID: "x.y"}}, on, taint.State{}, false, "ask"},
		{"a refused rewrite keeps the ask", redirectJudge{first: askDecision("git.reset-hard"), later: policy.Decision{Verdict: policy.Allow}, rewriteErr: &policy.RedirectError{Code: policy.RefuseCompound}}, on, taint.State{}, false, "ask"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			j := tt.judge
			rg := redirectRig(t, &j, tt.cfg)
			rg.taint.st = tt.taint
			got := rg.ev.PreToolUse(context.Background(), preBash(t, redirectOriginal))
			if (got.UpdatedInput != nil) != tt.want {
				t.Fatalf("rewritten = %v, want %v (decision %+v)", got.UpdatedInput != nil, tt.want, got)
			}
			if got.Verdict != tt.verdict {
				t.Errorf("verdict = %q, want %q", got.Verdict, tt.verdict)
			}
			if !tt.want {
				return
			}
			f := got.UpdatedInput.Fields
			if f["command"] != redirectRewritten || f["description"] != "keep me" {
				t.Errorf("updated input = %v", f)
			}
			if got.Notice == "" {
				t.Error("no notice for the person")
			}
			e := rg.audit.entries[len(rg.audit.entries)-1]
			if e.Shape != "git reset --hard" || e.Rewrite != "git stash push -u" || e.Rule != got.RuleID {
				t.Errorf("audit entry = %+v", e)
			}
		})
	}
}

func TestRedirectIsJudgedLikeAnyCall(t *testing.T) {
	j := &redirectJudge{first: askDecision("git.reset-hard"), later: policy.Decision{Verdict: policy.Allow}}
	rg := redirectRig(t, j, Redirect{Enabled: true, Rules: []string{"git.*"}})
	rg.ev.PreToolUse(context.Background(), preBash(t, redirectOriginal))
	if len(j.seen) != 2 || j.seen[1] != redirectRewritten {
		t.Errorf("judged commands = %v, want the original and the rewrite", j.seen)
	}
}

func TestRedirectOnlyForBash(t *testing.T) {
	j := &redirectJudge{first: askDecision("git.reset-hard"), later: policy.Decision{Verdict: policy.Allow}}
	rg := redirectRig(t, j, Redirect{Enabled: true, Rules: []string{"git.*"}})
	in := input(t, `{"hook_event_name":"PreToolUse","session_id":"s1","cwd":"/work/proj","tool_name":"PowerShell","tool_input":{"command":"git reset --hard"}}`)
	if got := rg.ev.PreToolUse(context.Background(), in); got.UpdatedInput != nil {
		t.Errorf("PowerShell was rewritten: %+v", got)
	}
}

func TestRedirectNeedsClockAndProtectionList(t *testing.T) {
	if (Redirect{Enabled: true, Rules: []string{"git.*"}}).Eligible("git.reset-hard") {
		t.Error("a setting without the protection list must redirect nothing")
	}
	r, err := NewRedirect(Redirect{Enabled: true, Rules: []string{"git.*"}})
	if err != nil {
		t.Fatal(err)
	}
	j := &redirectJudge{first: askDecision("git.reset-hard"), later: policy.Decision{Verdict: policy.Allow}}
	rg := newRig(t)
	rg.ev.d.Judge, rg.ev.d.Redirect = j, r
	if got := rg.ev.PreToolUse(context.Background(), preBash(t, redirectOriginal)); got.UpdatedInput != nil {
		t.Error("a setting without a clock must redirect nothing")
	}
}

func TestRedirectEligible(t *testing.T) {
	r, _ := NewRedirect(Redirect{Enabled: true, Rules: []string{"git.*", "privilege.chmod-world-writable"}})
	for id, want := range map[string]bool{
		"git.reset-hard": true, "privilege.chmod-world-writable": true, "privilege.setuid": false,
		"selfprotect.x": false, "taint.gate": false, "engine.internal": false, "zaslon.unknown-tool": false, "gitx.y": false,
	} {
		if got := r.Eligible(id); got != want {
			t.Errorf("Eligible(%q) = %v, want %v", id, got, want)
		}
	}
}
