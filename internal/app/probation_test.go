package app

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/policy"
)

// memLog is an in-memory file system for the approvals file and the probation log.
type memLog struct {
	files      map[string][]byte
	failAppend bool
}

func (m *memLog) ReadFile(name string) ([]byte, error) {
	d, ok := m.files[name]
	if !ok {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	return d, nil
}

func (m *memLog) WriteFile(name string, data []byte, _ fs.FileMode) error {
	m.files[name] = data
	return nil
}

func (m *memLog) AppendFile(name string, data []byte, _ fs.FileMode) error {
	if m.failAppend {
		return errors.New("disk full")
	}
	m.files[name] = append(m.files[name], data...)
	return nil
}

// probationRig is an approval rig whose approval is stored in a real store and watched by a real probation.
func probationRig(t *testing.T) (*rig, *memLog, *approval.Store) {
	t.Helper()
	r := newRig(t)
	ac, err := approval.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	mem := &memLog{files: map[string][]byte{}}
	store := approval.Open(mem, "/state/approvals.json", ac)
	if _, err := store.Add(approval.NewApproval{
		Scope: approval.Scope{Kind: approval.KindRule, Value: "git.force-push"},
		Shape: "Bash git push --force origin <arg>", Project: approval.Project{Path: "/work/proj"}, TTL: time.Hour,
	}, apprNow); err != nil {
		t.Fatal(err)
	}
	r.ev.d.Approvals = &Approvals{
		Config: ac, Source: store, Shaper: approval.NewShaper(ac), Now: func() time.Time { return apprNow },
		Probation: approval.NewProbation(mem, "/state/probation.jsonl", ac, store),
	}
	r.judge.d = policy.Decision{Verdict: policy.Ask, RuleID: "git.force-push", Reason: "force push"}
	return r, mem, store
}

func TestProbationLogsEveryLoweredCallWithoutTheApproval(t *testing.T) {
	r, mem, _ := probationRig(t)
	d := r.ev.PreToolUse(context.Background(), input(t, forcePush))
	if d.Verdict != "allow" {
		t.Fatalf("decision = %+v", d)
	}
	log := string(mem.files["/state/probation.jsonl"])
	for _, want := range []string{`"verdict":"ask"`, `"rule":"git.force-push"`, `"project":"/work/proj"`, `"cwd":"project"`, `"agent":"main"`} {
		if !strings.Contains(log, want) {
			t.Errorf("record lacks %s:\n%s", want, log)
		}
	}
	if strings.Contains(log, `"session":"s"`) {
		t.Error("the session id is written, not its hash")
	}
	if len(r.errs) != 0 {
		t.Errorf("errors: %v", r.errs)
	}
}

func TestProbationHardSignalAsksNowAndNamesTheReason(t *testing.T) {
	r, _, store := probationRig(t)
	r.ev.d.Approvals.Remote = func(string) string { return "" }
	r.ev.PreToolUse(context.Background(), input(t, forcePush))
	flip := r.ev.d.Approvals
	flip.Remote = func(string) string { return "github.com/acme/other" }
	d := r.ev.PreToolUse(context.Background(), input(t, forcePush))
	// A typed approval has this signal: the remote changed after the first call.
	if d.Verdict != "ask" || !strings.Contains(d.Reason, "suspended") || !strings.Contains(d.Reason, "git remote") {
		t.Fatalf("decision = %+v", d)
	}
	list, _ := store.List()
	if list[0].Suspended == nil {
		t.Fatal("the approval was not suspended")
	}
	// The next call asks again with the reason, even though the call is as before.
	flip.Remote = func(string) string { return "" }
	d = r.ev.PreToolUse(context.Background(), input(t, forcePush))
	if d.Verdict != "ask" || !strings.Contains(d.Reason, "suspended on") || !strings.Contains(d.Reason, list[0].ID) {
		t.Errorf("next call = %+v", d)
	}
}

func TestProbationSoftSignalStillAllows(t *testing.T) {
	r, mem, _ := probationRig(t)
	r.judge.d.Blast = ""
	r.ev.PreToolUse(context.Background(), input(t, forcePush))
	r.judge.d.Blast = "git-rewrite"
	d := r.ev.PreToolUse(context.Background(), input(t, forcePush))
	if d.Verdict != "allow" {
		t.Fatalf("a soft signal must not stop the call: %+v", d)
	}
	if !strings.Contains(string(mem.files["/state/probation.jsonl"]), "larger_blast") {
		t.Error("the soft signal was not recorded")
	}
}

func TestProbationFailureNeverBlocksOrAllowsMore(t *testing.T) {
	r, mem, _ := probationRig(t)
	mem.failAppend = true
	d := r.ev.PreToolUse(context.Background(), input(t, forcePush))
	if d.Verdict != "allow" || len(r.errs) == 0 {
		t.Errorf("the approved call must run and the failure be reported: %+v %v", d, r.errs)
	}
	// The same call without any approval stays an ask: the probation adds nothing.
	r2 := newRig(t)
	r2.judge.d = policy.Decision{Verdict: policy.Ask, RuleID: "git.force-push"}
	if d := r2.ev.PreToolUse(context.Background(), input(t, forcePush)); d.Verdict != "ask" {
		t.Errorf("no approval: %+v", d)
	}
}

func TestProbationDoesNotTouchCallsWithoutApproval(t *testing.T) {
	r, mem, _ := probationRig(t)
	r.judge.d.RuleID = "git.other"
	d := r.ev.PreToolUse(context.Background(), input(t, forcePush))
	if d.Verdict != "ask" || strings.Contains(d.Reason, "suspended") || len(mem.files["/state/probation.jsonl"]) != 0 {
		t.Errorf("%+v log=%q", d, mem.files["/state/probation.jsonl"])
	}
}

func TestEverySignalHasAMessage(t *testing.T) {
	msg := newRig(t).ev.d.Msg
	for _, name := range approval.KnownSignals() {
		if got := SignalText(msg, name); got == name || got == "" {
			t.Errorf("signal %s has no message", name)
		}
	}
}
