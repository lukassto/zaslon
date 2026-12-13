package app

import (
	"context"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// footJudge is a judge that also reports a footprint, like the policy engine.
type footJudge struct {
	*fakeJudge
	fp    policy.Footprint
	asked int
}

func (j *footJudge) Footprint(policy.Call) policy.Footprint {
	j.asked++
	return j.fp
}

func place(forms ...string) []string { return forms }

var insideTree = policy.Footprint{Known: true, Places: [][]string{place("/work/proj"), place("/work/proj/a.txt")}}

const (
	pushCall   = `{"hook_event_name":"PreToolUse","session_id":"s","tool_use_id":"tu-1","cwd":"/work/proj","tool_name":"Bash","tool_input":{"command":"git push --force origin main; rm -rf x"}}`
	pushSubCal = `{"hook_event_name":"PreToolUse","session_id":"s","tool_use_id":"tu-1","cwd":"/work/proj","agent_id":"a1","agent_type":"implementer","tool_name":"Bash","tool_input":{"command":"git push --force origin main; rm -rf x"}}`
)

// releaseRig is a rig whose judge asks for rule and that holds one release.
func releaseRig(t *testing.T, rule string, rel approval.Release, fp policy.Footprint) (*rig, *footJudge) {
	t.Helper()
	r := newRig(t)
	ac, err := approval.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	a := approval.Approval{
		ID: "rel12345", Kind: approval.KindRelease, Release: &rel,
		Created: apprNow.Format(time.RFC3339), Expires: apprNow.Add(time.Hour).Format(time.RFC3339),
	}
	r.ev.d.Approvals = &Approvals{
		Config: ac, Source: fakeApprovals{list: []approval.Approval{a}}, Shaper: approval.NewShaper(ac),
		Now: func() time.Time { return apprNow },
	}
	r.judge.d = policy.Decision{Verdict: policy.Ask, RuleID: rule, Reason: "force push"}
	fj := &footJudge{fakeJudge: r.judge, fp: fp}
	r.ev.d.Judge = fj
	return r, fj
}

func TestReleaseLowersAnAskAndIsAudited(t *testing.T) {
	tests := []struct {
		name  string
		rel   approval.Release
		scope string
	}{
		{"directory", approval.Release{Dir: "/work/proj"}, "dir"},
		{"session", approval.Release{Session: audit.HashSession("s")}, "session"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := releaseRig(t, "git.force-push", tt.rel, insideTree)
			d := r.ev.PreToolUse(context.Background(), input(t, pushCall))
			if d.Verdict != "allow" || d.RuleID != "git.force-push" {
				t.Errorf("decision = %+v", d)
			}
			if len(r.notify.got) != 0 {
				t.Error("a human was notified of a released call")
			}
			e := r.audit.entries[0]
			if e.Approval != "rel12345" || e.Reason != "release."+tt.scope || e.Rule != "git.force-push" || e.Verdict != "allow" {
				t.Errorf("audit entry = %+v", e)
			}
		})
	}
}

func TestReleaseNeverApplies(t *testing.T) {
	dir := approval.Release{Dir: "/work/proj"}
	sess := approval.Release{Session: audit.HashSession("s")}
	tests := []struct {
		name string
		rule string
		rel  approval.Release
		fp   policy.Footprint
		st   taint.State
		d    policy.Verdict
		doc  string
		now  time.Time
	}{
		{"directory: a path outside", "git.force-push", dir, policy.Footprint{Known: true, Places: [][]string{place("/work/proj"), place("/etc/hosts")}}, taint.State{}, policy.Ask, pushCall, apprNow},
		{"directory: unknown footprint", "git.force-push", dir, policy.Footprint{}, taint.State{}, policy.Ask, pushCall, apprNow},
		{"directory: link leaves the tree", "git.force-push", dir, policy.Footprint{Known: true, Places: [][]string{place("/work/proj"), place("/work/proj/out", "/etc")}}, taint.State{}, policy.Ask, pushCall, apprNow},
		{"session: other session", "git.force-push", approval.Release{Session: audit.HashSession("other")}, insideTree, taint.State{}, policy.Ask, pushCall, apprNow},
		{"tainted session, directory", "git.force-push", dir, insideTree, taint.State{Tainted: true, Tier: taint.TierSemi}, policy.Ask, pushCall, apprNow},
		{"tainted session, session", "git.force-push", sess, insideTree, taint.State{Tainted: true, Tier: taint.TierUntrusted}, policy.Ask, pushCall, apprNow},
		{"subagent without the flag, directory", "git.force-push", dir, insideTree, taint.State{}, policy.Ask, pushSubCal, apprNow},
		{"subagent without the flag, session", "git.force-push", sess, insideTree, taint.State{}, policy.Ask, pushSubCal, apprNow},
		{"deny stays deny, directory", "git.force-push", dir, insideTree, taint.State{}, policy.Deny, pushCall, apprNow},
		{"deny stays deny, session", "git.force-push", sess, insideTree, taint.State{}, policy.Deny, pushCall, apprNow},
		{"guard rule", "selfprotect.guard-file-write", sess, insideTree, taint.State{}, policy.Ask, pushCall, apprNow},
		{"canary rule", "canary.registry-unreadable", sess, insideTree, taint.State{}, policy.Ask, pushCall, apprNow},
		{"fail closed rule", "failclosed.dynamic-command", sess, insideTree, taint.State{}, policy.Ask, pushCall, apprNow},
		{"unknown tool answer", "zaslon.unknown-tool", sess, insideTree, taint.State{}, policy.Ask, pushCall, apprNow},
		{"credential read", "secrets.credential-read", sess, insideTree, taint.State{}, policy.Ask, pushCall, apprNow},
		{"cloud credential rule", "cloud.aws-key-and-stack", sess, insideTree, taint.State{}, policy.Ask, pushCall, apprNow},
		{"expired at the second it ends", "git.force-push", sess, insideTree, taint.State{}, policy.Ask, pushCall, apprNow.Add(time.Hour)},
		{"expired long ago", "git.force-push", dir, insideTree, taint.State{}, policy.Ask, pushCall, apprNow.Add(25 * time.Hour)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := releaseRig(t, tt.rule, tt.rel, tt.fp)
			r.judge.d.Verdict = tt.d
			r.taint.st = tt.st
			r.ev.d.Approvals.Now = func() time.Time { return tt.now }
			got := r.ev.PreToolUse(context.Background(), input(t, tt.doc))
			if got.Verdict != string(tt.d) {
				t.Errorf("verdict = %q, want %q", got.Verdict, tt.d)
			}
			if e := r.audit.entries[0]; e.Approval != "" || e.Reason != "" {
				t.Errorf("the entry names a release: %+v", e)
			}
		})
	}
}

func TestReleaseExpiryAtBothEnds(t *testing.T) {
	for _, tt := range []struct {
		name string
		now  time.Time
		want string
	}{
		{"at creation", apprNow, "allow"},
		{"last second", apprNow.Add(time.Hour - time.Second), "allow"},
		{"at expiry", apprNow.Add(time.Hour), "ask"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := releaseRig(t, "git.force-push", approval.Release{Dir: "/work/proj"}, insideTree)
			r.ev.d.Approvals.Now = func() time.Time { return tt.now }
			if got := r.ev.PreToolUse(context.Background(), input(t, pushCall)); got.Verdict != tt.want {
				t.Errorf("verdict = %q, want %q", got.Verdict, tt.want)
			}
		})
	}
}

func TestReleaseSubagentsOnlyWithTheFlag(t *testing.T) {
	for _, rel := range []approval.Release{
		{Dir: "/work/proj", Subagents: true},
		{Session: audit.HashSession("s"), Subagents: true},
	} {
		r, _ := releaseRig(t, "git.force-push", rel, insideTree)
		if got := r.ev.PreToolUse(context.Background(), input(t, pushSubCal)); got.Verdict != "allow" {
			t.Errorf("%+v: verdict = %q", rel, got.Verdict)
		}
	}
}

func TestReleaseAsksTheJudgeForOneFootprint(t *testing.T) {
	for _, rel := range []approval.Release{{Session: audit.HashSession("s")}, {Dir: "/work/proj"}} {
		r, fj := releaseRig(t, "git.force-push", rel, insideTree)
		if got := r.ev.PreToolUse(context.Background(), input(t, pushCall)); got.Verdict != "allow" || fj.asked != 1 {
			t.Errorf("%+v: verdict %q, footprints asked %d", rel, got.Verdict, fj.asked)
		}
	}
}

// TestReleaseNeverLowersACallThatMayReachTheGuard covers every form of
// reaching the zaslon binary: the judge reports what the call runs, and a
// release of the session or of the directory, and a typed approval, leave the
// ask as it is.
func TestReleaseNeverLowersACallThatMayReachTheGuard(t *testing.T) {
	guarded := map[string]policy.Footprint{
		"plain command":             {Known: true, Places: insideTree.Places, Commands: []string{"zaslon"}},
		"path to the binary":        {Known: true, Places: insideTree.Places, Commands: []string{"zaslon", "zaslon"}},
		"computed command word":     {Known: true, Places: insideTree.Places, ComputedWord: true},
		"code that spells the name": {Known: true, Places: insideTree.Places, Commands: []string{"python3"}, Computed: true, InlineCode: true, Texts: []string{"subprocess.run(['zaslon','allow'])"}},
		"code with a computed flag": {Known: true, Places: insideTree.Places, Commands: []string{"python3"}, Computed: true, InlineCode: true, Texts: []string{"run(['z'+'aslon','al'+'low'])"}},
		"a guard rule matched":      {Known: true, Places: insideTree.Places, GuardRule: true},
		"name in the shell text":    {Known: true, Places: insideTree.Places, Commands: []string{"sh"}, Texts: []string{"Z=zaslon; $Z allow --dir ~"}},
	}
	for name, fp := range guarded {
		for _, rel := range []approval.Release{{Session: audit.HashSession("s"), Subagents: true}, {Dir: "/work/proj"}} {
			r, _ := releaseRig(t, "git.force-push", rel, fp)
			if got := r.ev.PreToolUse(context.Background(), input(t, pushCall)); got.Verdict != "ask" {
				t.Errorf("%s, release %+v: verdict %q, want ask", name, rel, got.Verdict)
			}
		}
		r := approvalRig(t, "git.force-push", nil)
		r.ev.d.Judge = &footJudge{fakeJudge: r.judge, fp: fp}
		if got := r.ev.PreToolUse(context.Background(), input(t, forcePush)); got.Verdict != "ask" {
			t.Errorf("%s, typed approval: verdict %q, want ask", name, got.Verdict)
		}
	}
	// The twin: a call that runs something else is lowered.
	r, _ := releaseRig(t, "git.force-push", approval.Release{Session: audit.HashSession("s")}, policy.Footprint{Known: true, Places: insideTree.Places, Commands: []string{"git"}, Texts: []string{"git push"}})
	if got := r.ev.PreToolUse(context.Background(), input(t, pushCall)); got.Verdict != "allow" {
		t.Errorf("benign twin: verdict %q", got.Verdict)
	}
}

func TestReleaseNeedsAJudgeThatKnowsFootprints(t *testing.T) {
	for _, rel := range []approval.Release{{Dir: "/work/proj"}, {Session: audit.HashSession("s")}} {
		r, _ := releaseRig(t, "git.force-push", rel, insideTree)
		r.ev.d.Judge = r.judge // the plain judge has no Footprint
		if got := r.ev.PreToolUse(context.Background(), input(t, pushCall)); got.Verdict != "ask" {
			t.Errorf("%+v: verdict = %q", rel, got.Verdict)
		}
	}
}

func TestTypedApprovalComesBeforeARelease(t *testing.T) {
	r := approvalRig(t, "git.force-push", nil)
	rel := approval.Release{Session: audit.HashSession("s")}
	r.ev.d.Approvals.Source = fakeApprovals{list: append(
		[]approval.Approval{{ID: "rel12345", Kind: approval.KindRelease, Release: &rel, Expires: apprNow.Add(time.Hour).Format(time.RFC3339)}},
		r.ev.d.Approvals.Source.(fakeApprovals).list...)}
	r.ev.PreToolUse(context.Background(), input(t, forcePush))
	if e := r.audit.entries[0]; e.Approval != "abc12345" || e.Reason != "" {
		t.Errorf("entry = %+v", e)
	}
}

func TestReleaseSourceFailureKeepsTheAskAndReportsOnce(t *testing.T) {
	r, _ := releaseRig(t, "git.force-push", approval.Release{Dir: "/work/proj"}, insideTree)
	r.ev.d.Approvals.Source = fakeApprovals{err: errBoom}
	if got := r.ev.PreToolUse(context.Background(), input(t, forcePush)); got.Verdict != "ask" || len(r.errs) != 1 {
		t.Errorf("verdict %q, errors %v", got.Verdict, r.errs)
	}
}

// TestReleaseExcludesCredentialAndGuardRules spot checks the data lists of the
// rules a release never lowers. The test in cmd/zaslon reads every rule that
// carries the credential_read capability from the packs.
func TestReleaseExcludesCredentialAndGuardRules(t *testing.T) {
	ac, err := approval.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{
		"secrets.credential-read", "secrets.private-credential-read", "secrets.credential-config-write", "secrets.secret-command",
		"cloud.aws-secret-read", "cloud.aws-ssm-decrypt", "cloud.kubectl-delete-secret", "cloud.secret-store-destroy",
		"selfprotect.guard-file-write", "selfdisable.agent", "canary.decoy-read", "failclosed.parse", "zaslon.unknown-tool", "engine.internal", "policy.project",
	} {
		if ac.ReleaseEligible(id) {
			t.Errorf("a release may lower %s", id)
		}
	}
	for _, id := range []string{"git.force-push", "filesystem.rm-recursive", "network.fetch-unknown-host"} {
		if !ac.ReleaseEligible(id) {
			t.Errorf("a release may not lower %s", id)
		}
	}
}
