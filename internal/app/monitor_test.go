package app

import (
	"context"
	"testing"

	"github.com/lukassto/zaslon/internal/policy"
)

func mustMonitor(t *testing.T, all bool, rules ...string) Monitor {
	t.Helper()
	m, err := NewMonitor(all, rules)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMonitorObserves(t *testing.T) {
	tests := []struct {
		name    string
		all     bool
		rules   []string
		verdict policy.Verdict
		rule    string
		want    bool
	}{
		{"enforce by default", false, nil, policy.Ask, "git.force-push", false},
		{"global ask", true, nil, policy.Ask, "git.force-push", true},
		{"global deny", true, nil, policy.Deny, "git.force-push", true},
		{"allow is never observed", true, nil, policy.Allow, "default.allow", false},
		{"listed id", false, []string{"git.force-push"}, policy.Ask, "git.force-push", true},
		{"other id stays enforced", false, []string{"git.force-push"}, policy.Ask, "git.reset-hard", false},
		{"pack pattern", false, []string{"git.*"}, policy.Deny, "git.reset-hard", true},
		{"pack pattern is not a prefix of another pack", false, []string{"git.*"}, policy.Ask, "gitlab.x", false},
		{"global spares selfprotect", true, nil, policy.Deny, "selfprotect.zaslon-cli", false},
		{"global spares canary", true, nil, policy.Deny, "canary.decoy-read", false},
		{"global spares failclosed", true, nil, policy.Ask, "failclosed.unparseable", false},
		{"pack pattern spares selfprotect", false, []string{"selfprotect.*"}, policy.Deny, "selfprotect.zaslon-cli", false},
		{"exact id covers selfprotect", false, []string{"selfprotect.zaslon-cli"}, policy.Deny, "selfprotect.zaslon-cli", true},
		{"exact id covers canary", true, []string{"canary.decoy-read"}, policy.Ask, "canary.decoy-read", true},
		{"engine error stays ask even when listed", true, []string{"engine.internal"}, policy.Ask, "engine.internal", false},
		{"setup answer stays ask even when listed", true, []string{"zaslon.config"}, policy.Ask, "zaslon.config", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := mustMonitor(t, tt.all, tt.rules...)
			if got := m.Observes(policy.Decision{Verdict: tt.verdict, RuleID: tt.rule}); got != tt.want {
				t.Errorf("Observes = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMonitorActive(t *testing.T) {
	if mustMonitor(t, false).Active() || !mustMonitor(t, true).Active() || !mustMonitor(t, false, "a.b").Active() {
		t.Error("Active does not follow All and Rules")
	}
}

func TestEvaluatorEnforceVersusMonitor(t *testing.T) {
	ask := policy.Decision{Verdict: policy.Ask, RuleID: "fs.rm", Reason: "deletes", Intent: "rm"}
	enforce := newRig(t)
	enforce.judge.d = ask
	if d := enforce.ev.PreToolUse(context.Background(), input(t, bashDoc)); d.Verdict != "ask" || d.Reason == "" {
		t.Fatalf("enforce decision = %+v", d)
	}
	if enforce.audit.entries[0].Monitored || len(enforce.notify.got) != 1 {
		t.Errorf("enforce entry %+v, notified %d", enforce.audit.entries[0], len(enforce.notify.got))
	}

	mon := newRig(t)
	mon.judge.d = ask
	mon.ev.d.Monitor = mustMonitor(t, true)
	d := mon.ev.PreToolUse(context.Background(), input(t, bashDoc))
	if d.Verdict != "allow" || d.Reason != "" || d.RuleID != "" {
		t.Errorf("monitor decision = %+v, want a bare allow", d)
	}
	e := mon.audit.entries[0]
	if !e.Monitored || e.Verdict != "ask" || e.Rule != "fs.rm" {
		t.Errorf("monitor entry = %+v, want the verdict that would have applied", e)
	}
	if len(mon.notify.got) != 0 {
		t.Errorf("a monitored call notified the user: %+v", mon.notify.got)
	}
}

func TestEvaluatorMonitorKeepsSelfProtection(t *testing.T) {
	r := newRig(t)
	r.judge.d = policy.Decision{Verdict: policy.Deny, RuleID: "selfprotect.zaslon-cli", Reason: "no"}
	r.ev.d.Monitor = mustMonitor(t, true)
	d := r.ev.PreToolUse(context.Background(), input(t, bashDoc))
	if d.Verdict != "deny" || r.audit.entries[0].Monitored {
		t.Errorf("decision %+v, entry %+v: self-protection must stay enforced", d, r.audit.entries[0])
	}
}
