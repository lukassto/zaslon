package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

type fakeJudge struct {
	d     policy.Decision
	calls []policy.Call
	state []taint.State
}

func (j *fakeJudge) Evaluate(c policy.Call, st taint.State) policy.Decision {
	j.calls = append(j.calls, c)
	j.state = append(j.state, st)
	return j.d
}

func (j *fakeJudge) Explain(c policy.Call, st taint.State) policy.Decision { return j.Evaluate(c, st) }

type fakeTaint struct {
	st      taint.State
	getErr  error
	markErr error
	marks   []taint.Source
	// blocks lists the session of every Block, in order.
	blocks   []string
	blockErr error
	// projects lists the project of every Mark, in order.
	projects []string
	// sessions lists the session id of every Get and Mark, in order.
	sessions []string
}

func (f *fakeTaint) Get(session string) (taint.State, error) {
	f.sessions = append(f.sessions, session)
	return f.st, f.getErr
}

func (f *fakeTaint) Block(session string) error {
	f.blocks = append(f.blocks, session)
	return f.blockErr
}

func (f *fakeTaint) Mark(session string, s taint.Source, opts ...taint.MarkOption) error {
	f.sessions = append(f.sessions, session)
	f.projects = append(f.projects, taint.ProjectOf(opts...))
	if f.markErr != nil {
		return f.markErr
	}
	f.marks = append(f.marks, s)
	return nil
}

type fakeAudit struct {
	entries []audit.Entry
	err     error
}

func (f *fakeAudit) Append(e audit.Entry) error {
	f.entries = append(f.entries, e)
	return f.err
}

type fakeNotify struct{ got []hook.Decision }

func (f *fakeNotify) Notify(_ context.Context, d hook.Decision) { f.got = append(f.got, d) }

type rig struct {
	ev     *Evaluator
	judge  *fakeJudge
	taint  *fakeTaint
	audit  *fakeAudit
	notify *fakeNotify
	errs   []error
}

func newRig(t *testing.T) *rig {
	t.Helper()
	msg, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{judge: &fakeJudge{d: policy.Decision{Verdict: policy.Allow}}, taint: &fakeTaint{}, audit: &fakeAudit{}, notify: &fakeNotify{}}
	r.ev, err = New(Deps{
		Judge: r.judge, Taint: r.taint, Audit: r.audit, Notify: r.notify, Msg: msg,
		OnError: func(e error) { r.errs = append(r.errs, e) },
		Call:    CallContext{Home: "/home/u", ProjectDir: "/work/proj"},
		Version: "9.9.9",
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

var errBoom = errors.New("boom")

// input builds a hook.Input from JSON text.
func input(t *testing.T, doc string) hook.Input {
	t.Helper()
	in, err := hook.ParseInputBytes([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
