package app

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// rulesJudge answers by the first word of the command: "ask1" and "ask2" ask
// with two different rules, "deny" denies and anything else is allowed.
type rulesJudge struct{ *policy.Engine }

func (rulesJudge) Evaluate(c policy.Call, _ taint.State) policy.Decision {
	switch c.Command {
	case "ask1":
		return policy.Decision{Verdict: policy.Ask, RuleID: "test.one", Reason: "first"}
	case "ask2":
		return policy.Decision{Verdict: policy.Ask, RuleID: "test.two", Reason: "second"}
	case "deny":
		return policy.Decision{Verdict: policy.Deny, RuleID: "test.deny", Reason: "no"}
	}
	return policy.Decision{Verdict: policy.Allow}
}

func (j rulesJudge) Explain(c policy.Call, st taint.State) policy.Decision { return j.Evaluate(c, st) }

type failingCounter struct{}

func (failingCounter) Bump(string, string) (int, error) { return 0, errors.New("disk full") }

type repeatRig struct {
	ev      *Evaluator
	store   *taint.Store
	reports []error
}

func newRepeatRig(t *testing.T, after int) *repeatRig {
	t.Helper()
	store, err := taint.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	eng, err := policy.New(policy.Options{FS: bareFS{}})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	r := &repeatRig{store: store}
	r.ev, err = New(Deps{
		Judge: rulesJudge{eng}, Taint: store, Audit: &fakeAudit{}, Msg: msg,
		Call:      CallContext{Home: "/home/u", ProjectDir: "/work/proj"},
		AskRepeat: &AskRepeat{After: after, Counter: NewSessionAskCounter(store)},
		OnError:   func(err error) { r.reports = append(r.reports, err) },
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *repeatRig) bash(t *testing.T, session, cmd string) hook.Decision {
	t.Helper()
	return r.ev.PreToolUse(t.Context(), input(t, `{"hook_event_name":"PreToolUse","session_id":"`+session+`","cwd":"/work/proj","tool_name":"Bash","tool_input":`+bashIn(cmd)+`}`))
}

func TestAskRepeatNoticeStartsAtThreshold(t *testing.T) {
	r := newRepeatRig(t, 3)
	for i := 1; i <= 5; i++ {
		d := r.bash(t, "s1", "ask1")
		if d.Verdict != hook.VerdictAsk {
			t.Fatalf("ask %d: verdict %q, want ask", i, d.Verdict)
		}
		has := strings.Contains(d.Reason, "ask number")
		if want := i >= 3; has != want {
			t.Errorf("ask %d: reason %q, notice present %v, want %v", i, d.Reason, has, want)
		}
		if i == 5 && !strings.HasSuffix(d.Reason, "This is ask number 5 of this kind in this session.") {
			t.Errorf("reason %q does not end with the notice", d.Reason)
		}
		if !strings.HasPrefix(d.Reason, "first") {
			t.Errorf("ask %d: reason %q lost its own text", i, d.Reason)
		}
	}
}

func TestAskRepeatCountsPerSessionAndRule(t *testing.T) {
	r := newRepeatRig(t, 2)
	r.bash(t, "s1", "ask1")
	if d := r.bash(t, "s2", "ask1"); strings.Contains(d.Reason, "ask number") {
		t.Errorf("another session shares the count: %q", d.Reason)
	}
	if d := r.bash(t, "s1", "ask2"); strings.Contains(d.Reason, "ask number") {
		t.Errorf("another rule shares the count: %q", d.Reason)
	}
	if d := r.bash(t, "s1", "ask1"); !strings.Contains(d.Reason, "ask number 2") {
		t.Errorf("second ask of s1 and test.one: %q", d.Reason)
	}
}

func TestAskRepeatCountsOnlyAsks(t *testing.T) {
	r := newRepeatRig(t, 2)
	for range 4 {
		if d := r.bash(t, "s1", "deny"); d.Verdict != hook.VerdictDeny || d.Reason != "no" {
			t.Fatalf("deny changed: %+v", d)
		}
		if d := r.bash(t, "s1", "ok"); d.Verdict != hook.VerdictAllow || d.Reason != "" {
			t.Fatalf("allow changed: %+v", d)
		}
	}
	if data, _ := r.store.ReadSidecar("s1", askCountSuffix); data != nil {
		t.Errorf("denies and allows were counted: %s", data)
	}
	if d := r.bash(t, "s1", "ask1"); strings.Contains(d.Reason, "ask number") {
		t.Errorf("first ask has a notice: %q", d.Reason)
	}
}

func TestAskRepeatOffAndNil(t *testing.T) {
	for _, after := range []int{0, -1} {
		r := newRepeatRig(t, after)
		for range 4 {
			if d := r.bash(t, "s1", "ask1"); d.Reason != "first" {
				t.Fatalf("after=%d: reason %q", after, d.Reason)
			}
		}
	}
	r := newRepeatRig(t, 1)
	r.ev.d.AskRepeat = nil
	if d := r.bash(t, "s1", "ask1"); d.Reason != "first" {
		t.Errorf("nil AskRepeat: reason %q", d.Reason)
	}
}

func TestAskRepeatStoreFailureKeepsVerdict(t *testing.T) {
	r := newRepeatRig(t, 1)
	r.ev.d.AskRepeat.Counter = failingCounter{}
	d := r.bash(t, "s1", "ask1")
	if d.Verdict != hook.VerdictAsk || d.RuleID != "test.one" || d.Reason != "first" {
		t.Errorf("got %+v, want the plain ask", d)
	}
	if len(r.reports) != 1 {
		t.Errorf("reports %v, want the failure reported once", r.reports)
	}
}

func TestAskRepeatDamagedFileKeepsVerdict(t *testing.T) {
	r := newRepeatRig(t, 1)
	if err := r.store.UpdateSidecar("s1", askCountSuffix, func([]byte) ([]byte, error) { return []byte("nonsense"), nil }); err != nil {
		t.Fatal(err)
	}
	d := r.bash(t, "s1", "ask1")
	if d.Verdict != hook.VerdictAsk || d.Reason != "first" {
		t.Errorf("got %+v, want the plain ask", d)
	}
	if data, _ := r.store.ReadSidecar("s1", askCountSuffix); string(data) != "nonsense" {
		t.Errorf("the damaged file was overwritten: %s", data)
	}
}

func TestAskRepeatIsBounded(t *testing.T) {
	r := newRepeatRig(t, 1)
	c := NewSessionAskCounter(r.store)
	for i := range maxAskRules + 30 {
		if _, err := c.Bump("s1", "rule."+jsonNum(i)); err != nil {
			t.Fatal(err)
		}
	}
	data, err := r.store.ReadSidecar("s1", askCountSuffix)
	if err != nil {
		t.Fatal(err)
	}
	f, err := parseAskCount(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Rules) != maxAskRules {
		t.Errorf("%d rules kept, want %d", len(f.Rules), maxAskRules)
	}
	if n, _ := c.Bump("s1", "rule."+jsonNum(maxAskRules+29)); n != 2 {
		t.Errorf("newest rule lost its count: %d", n)
	}
}

func TestAskRepeatConcurrentHooks(t *testing.T) {
	r := newRepeatRig(t, 1000)
	c := NewSessionAskCounter(r.store)
	const workers, each = 8, 10
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range each {
				if _, err := c.Bump("s1", "test.one"); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	if n, err := c.Bump("s1", "test.one"); err != nil || n != workers*each+1 {
		t.Errorf("count %d, err %v, want %d", n, err, workers*each+1)
	}
}

func TestAskRepeatWordingInEveryLanguage(t *testing.T) {
	msg, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	loc, ok := any(msg).(messages.Localizer)
	if !ok {
		t.Fatal("the catalog is no Localizer")
	}
	want := map[string]string{
		"en": "ask number 5 of this kind in this session",
		"de": "Rückfrage Nummer 5",
		"ru": "запрос номер 5",
	}
	for tag, text := range want {
		if got := loc.For(tag).Text("app.ask_repeat", "n", "5"); !strings.Contains(got, text) {
			t.Errorf("%s: got %q, want it to contain %q", tag, got, text)
		}
	}
}
