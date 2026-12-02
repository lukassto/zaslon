package app

import (
	"context"
	"errors"
	"testing"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

const bashDoc = `{"hook_event_name":"PreToolUse","session_id":"sess-1","cwd":"/w","tool_name":"Bash","tool_input":{"command":"rm -rf /tmp/x"}}`

func TestNewRequiresDependencies(t *testing.T) {
	r := newRig(t)
	for name, d := range map[string]Deps{
		"no judge": {Taint: r.taint, Msg: r.ev.d.Msg},
		"no taint": {Judge: r.judge, Msg: r.ev.d.Msg},
		"no msg":   {Judge: r.judge, Taint: r.taint},
	} {
		if _, err := New(d); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestPreToolUse(t *testing.T) {
	r := newRig(t)
	r.judge.d = policy.Decision{Verdict: policy.Ask, RuleID: "fs.rm", Reason: "deletes", Intent: "rm", Alternative: "trash"}
	r.taint.st = taint.State{Tainted: true, Tier: taint.TierSemi}
	d := r.ev.PreToolUse(context.Background(), input(t, bashDoc))
	want := hook.Decision{Verdict: "ask", RuleID: "fs.rm", Reason: "deletes", Intent: "rm", Alternative: "trash"}
	if d != want {
		t.Errorf("decision = %+v", d)
	}
	if r.judge.state[0].Tier != taint.TierSemi || r.judge.calls[0].Command != "rm -rf /tmp/x" {
		t.Errorf("judge saw %+v %+v", r.judge.calls[0], r.judge.state[0])
	}
	if len(r.notify.got) != 1 || r.notify.got[0].RuleID != "fs.rm" {
		t.Errorf("notify = %+v", r.notify.got)
	}
	e := r.audit.entries[0]
	if e.Event != "pre" || e.Tool != "Bash" || e.Verdict != "ask" || e.Rule != "fs.rm" || e.ZaslonVersion != "9.9.9" || e.Session != "sess-1" {
		t.Errorf("audit entry = %+v", e)
	}
	if e.InputSHA256 != audit.HashInput([]byte("rm -rf /tmp/x")) || e.Preview != "" {
		t.Errorf("audit hash/preview = %q %q", e.InputSHA256, e.Preview)
	}
}

func TestPreToolUseAllowDoesNotNotify(t *testing.T) {
	r := newRig(t)
	r.ev.PreToolUse(context.Background(), input(t, bashDoc))
	if len(r.notify.got) != 0 || len(r.audit.entries) != 1 {
		t.Errorf("notify %v audit %d", r.notify.got, len(r.audit.entries))
	}
}

func TestPreToolUseHashesNonShellInputOnly(t *testing.T) {
	r := newRig(t)
	r.ev.PreToolUse(context.Background(), input(t, `{"hook_event_name":"PreToolUse","tool_name":"Read","cwd":"/w","tool_input":{"file_path":"/secret/path"}}`))
	e := r.audit.entries[0]
	if len(e.InputSHA256) != 64 || e.Preview != "" || e.Rule == "/secret/path" {
		t.Errorf("entry = %+v", e)
	}
}

func TestPreToolUseSurvivesStateAndAuditFailures(t *testing.T) {
	r := newRig(t)
	r.taint.st = taint.State{Tainted: true, Tier: taint.TierUntrusted}
	r.taint.getErr = errBoom
	r.audit.err = errors.New("disk full")
	r.ev.d.Notify = nil
	d := r.ev.PreToolUse(context.Background(), input(t, bashDoc))
	if d.Verdict != "allow" {
		t.Errorf("verdict = %q", d.Verdict)
	}
	if !r.judge.state[0].Tainted {
		t.Error("the pessimistic state did not reach the judge")
	}
	if len(r.errs) != 2 {
		t.Errorf("reported errors = %v", r.errs)
	}
}

func TestEvaluatorWithoutOptionalParts(t *testing.T) {
	r := newRig(t)
	ev, err := New(Deps{Judge: r.judge, Taint: r.taint, Msg: r.ev.d.Msg})
	if err != nil {
		t.Fatal(err)
	}
	ev.PreToolUse(context.Background(), input(t, bashDoc))
	ev.Post(context.Background(), input(t, `{"hook_event_name":"PostToolUse","tool_name":"WebFetch","tool_response":{"a":"b"}}`))
	r.taint.markErr = errBoom
	ev.Post(context.Background(), input(t, `{"hook_event_name":"PostToolUse","tool_name":"WebFetch","tool_response":{"a":"b"}}`))
}

func TestFailClosed(t *testing.T) {
	ev := FailClosed("zaslon.config", "broken")
	d := ev.PreToolUse(context.Background(), input(t, bashDoc))
	if d.Verdict != hook.VerdictAsk || d.RuleID != "zaslon.config" || d.Reason != "broken" {
		t.Errorf("decision = %+v", d)
	}
	if r, changed := ev.PostToolUse(context.Background(), input(t, bashDoc)); changed || r != nil {
		t.Error("post changed something")
	}
}
