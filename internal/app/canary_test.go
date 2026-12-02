package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/canary"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

var testHash = canary.HashConfig{Prefix: "canary:", Length: 8}

// The decoy value is built at run time, no literal secret shape is stored.
func decoyValue() string { return "DCY" + "-" + "VAL" + "-" + "5c1d9e07a3b4" }

var decoyCanary = canary.Canary{ID: "cn_abcdefghij", Kind: "api-key", Path: "/home/u/decoy/.api_key", Hash: "ab12cd34"}

const decoyRef = "canary:ab12cd34"

// fakeSnap finds the decoy path and the decoy value, nothing else.
type fakeSnap struct{ checks, matches int }

func (f *fakeSnap) Check(p string) (canary.Canary, bool) {
	f.checks++
	return decoyCanary, p == decoyCanary.Path
}

func (f *fakeSnap) Match(text string) []canary.Hit {
	f.matches++
	if strings.Contains(text, decoyValue()) {
		return []canary.Hit{{CanaryID: decoyCanary.ID, Ref: decoyRef, Kind: decoyCanary.Kind, Form: "plain"}}
	}
	return nil
}

func (f *fakeSnap) Canaries() []canary.Canary { return []canary.Canary{decoyCanary} }

func newCanary(snap CanarySnapshot, err error) *Canary {
	return NewCanary(func() (CanarySnapshot, error) { return snap, err }, testHash)
}

func canaryRig(t *testing.T, c *Canary) *rig {
	t.Helper()
	r := newRig(t)
	msg, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	r.ev, err = New(Deps{
		Judge: r.judge, Taint: r.taint, Audit: r.audit, Notify: r.notify, Msg: msg,
		OnError: func(e error) { r.errs = append(r.errs, e) },
		Call:    CallContext{Home: "/home/u", ProjectDir: "/work/proj"},
		Canary:  c,
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCanaryAdapterImplementsTheCheckerContract(t *testing.T) {
	snap := &fakeSnap{}
	c := newCanary(snap, nil)
	if ref, ok := c.Check(decoyCanary.Path); !ok || ref != decoyRef {
		t.Errorf("Check = %q %v", ref, ok)
	}
	if _, ok := c.Check("/work/x"); ok {
		t.Error("another path matched")
	}
	hits := c.Match("x " + decoyValue())
	if len(hits) != 1 || hits[0] != (policy.CanaryHit{Ref: decoyRef, Kind: "api-key", Form: "plain"}) {
		t.Errorf("hits = %+v", hits)
	}
	if c.Unreadable() || c.Err() != nil {
		t.Error("a clean load is readable")
	}
	if k, ok := c.Lookup(decoyRef); !ok || k.ID != decoyCanary.ID {
		t.Errorf("Lookup = %+v %v", k, ok)
	}
	if _, ok := c.Lookup("canary:zzzz"); ok {
		t.Error("unknown ref found")
	}
}

func TestCanaryLoadsOnce(t *testing.T) {
	n := 0
	c := NewCanary(func() (CanarySnapshot, error) { n++; return &fakeSnap{}, nil }, testHash)
	c.Check("/a")
	c.Match("x")
	c.Unreadable()
	if n != 1 {
		t.Errorf("loaded %d times", n)
	}
}

func TestCanaryPartialSnapshotWithErrorIsUsableAndUnreadable(t *testing.T) {
	c := newCanary(&fakeSnap{}, errors.New("1 record corrupt"))
	if !c.Unreadable() {
		t.Error("an error must make the registry unreadable")
	}
	if _, ok := c.Check(decoyCanary.Path); !ok {
		t.Error("the partial snapshot must still be used")
	}
}

func TestCanaryWithoutSnapshotFindsNothing(t *testing.T) {
	c := newCanary(nil, errors.New("dir unusable"))
	if _, ok := c.Check("/a"); ok || len(c.Match("x")) != 0 || !c.Unreadable() {
		t.Error("no snapshot must find nothing and be unreadable")
	}
	if len(c.describe([]string{"canary:x"})) == 0 {
		t.Error("describe must still name the ref")
	}
}

func TestCanaryRedactString(t *testing.T) {
	c := newCanary(&fakeSnap{}, nil)
	marker := "[REDACTED:" + decoyRef + "]"
	tests := []struct{ name, in, want string }{
		{"clean", "hello\nworld", "hello\nworld"},
		{"single", "key=" + decoyValue(), marker},
		{"line only", "before\nkey=" + decoyValue() + "\nafter", "before\n" + marker + "\nafter"},
	}
	for _, tt := range tests {
		got, refs := c.redactString(tt.in)
		if got != tt.want {
			t.Errorf("%s: got %q", tt.name, got)
		}
		if (tt.in != tt.want) != (len(refs) == 1) {
			t.Errorf("%s: refs = %v", tt.name, refs)
		}
		if strings.Contains(got, decoyValue()) {
			t.Errorf("%s: value survived", tt.name)
		}
	}
}

// splitSnap finds the value only in the joined text, like a value that a line
// wrap cut in two.
type splitSnap struct{ fakeSnap }

func (s *splitSnap) Match(text string) []canary.Hit {
	if strings.Contains(strings.ReplaceAll(text, "\n", ""), decoyValue()) {
		return []canary.Hit{{Ref: decoyRef, Kind: "api-key", Form: "plain"}}
	}
	return nil
}

func TestCanaryRedactStringFallsBackToTheWholeText(t *testing.T) {
	c := newCanary(&splitSnap{}, nil)
	v := decoyValue()
	got, refs := c.redactString("a\n" + v[:6] + "\n" + v[6:] + "\nz")
	if got != "[REDACTED:"+decoyRef+"]" || len(refs) != 1 {
		t.Errorf("got %q %v", got, refs)
	}
	long := strings.Repeat("\n", maxRedactLines+1) + v
	if got, _ := newCanary(&fakeSnap{}, nil).redactString(long); got != "[REDACTED:"+decoyRef+"]" {
		t.Errorf("a text with too many lines must be redacted whole, got %d bytes", len(got))
	}
}

func TestPostDecoyInBashOutputTaintsRedactsAndAudits(t *testing.T) {
	r := canaryRig(t, newCanary(&fakeSnap{}, nil))
	doc := post("Bash", `{"command":"cat x"}`, `{"stdout":"k=`+decoyValue()+`\nok","stderr":"","interrupted":false,"isImage":false}`)
	res := r.ev.Post(context.Background(), input(t, doc))
	if !res.Changed {
		t.Fatal("the output must be replaced")
	}
	out := mustJSON(t, res.Replacement)
	if strings.Contains(out, decoyValue()) || !strings.Contains(out, "[REDACTED:"+decoyRef+"]") || !strings.Contains(out, "ok") {
		t.Errorf("replacement = %s", out)
	}
	if !strings.Contains(res.Warning, decoyRef) {
		t.Errorf("warning = %q", res.Warning)
	}
	if len(r.taint.marks) != 1 || r.taint.marks[0] != (taint.Source{Kind: "canary", Ref: decoyRef, Tier: taint.TierUntrusted}) {
		t.Errorf("marks = %+v", r.taint.marks)
	}
	assertAuditHasNoValue(t, r.audit.entries)
	var found *audit.Entry
	for i, e := range r.audit.entries {
		if e.Rule == "canary.output" {
			found = &r.audit.entries[i]
		}
	}
	if found == nil || found.Reason != "decoy-in-output" || !strings.Contains(found.Preview, "id=cn_abcdefghij") || !strings.Contains(found.Preview, "path=/home/u/decoy/.api_key") {
		t.Errorf("audit = %+v", r.audit.entries)
	}
}

func TestPostDecoyInReadOutputWarnsWhenReplacementIsUnsupported(t *testing.T) {
	r := canaryRig(t, newCanary(&fakeSnap{}, nil))
	doc := post("Read", `{"file_path":"/home/u/decoy/.api_key"}`, `{"file":{"content":"`+decoyValue()+`"}}`)
	res := r.ev.Post(context.Background(), input(t, doc))
	if res.Changed {
		t.Error("the shape of Read is not known, no replacement")
	}
	if !strings.Contains(res.Warning, decoyRef) || !strings.Contains(res.Warning, "could not remove") {
		t.Errorf("warning = %q", res.Warning)
	}
	kinds := map[string]bool{}
	for _, m := range r.taint.marks {
		kinds[m.Kind] = true
	}
	if !kinds["canary"] {
		t.Errorf("marks = %+v", r.taint.marks)
	}
}

func TestPostCleanOutputHasNoCanaryEffects(t *testing.T) {
	r := canaryRig(t, newCanary(&fakeSnap{}, nil))
	res := r.ev.Post(context.Background(), input(t, post("Bash", `{"command":"ls"}`, `{"stdout":"a\nb","stderr":""}`)))
	if res.Changed || res.Warning != "" || len(r.taint.marks) != 0 || len(r.audit.entries) != 0 {
		t.Errorf("res=%+v marks=%v audit=%v", res, r.taint.marks, r.audit.entries)
	}
}

func TestPostTaintFailureForDecoyIsAWarning(t *testing.T) {
	r := canaryRig(t, newCanary(&fakeSnap{}, nil))
	r.taint.markErr = errBoom
	doc := post("Bash", `{"command":"cat x"}`, `{"stdout":"`+decoyValue()+`","stderr":""}`)
	res := r.ev.Post(context.Background(), input(t, doc))
	if !strings.Contains(res.Warning, "could not record") || len(r.errs) == 0 {
		t.Errorf("warning = %q errs = %v", res.Warning, r.errs)
	}
}

func TestPostWithoutCanaryBehavesAsBefore(t *testing.T) {
	r := newRig(t)
	doc := post("Bash", `{"command":"cat x"}`, `{"stdout":"`+decoyValue()+`","stderr":""}`)
	if res := r.ev.Post(context.Background(), input(t, doc)); res.Changed || res.Warning != "" {
		t.Errorf("res = %+v", res)
	}
}

func TestPreRecordsCanaryDecisionsByRefIdAndPath(t *testing.T) {
	r := canaryRig(t, newCanary(&fakeSnap{}, nil))
	r.judge.d = policy.Decision{Verdict: policy.Deny, RuleID: "canary.decoy-read", Reason: "x", Refs: []string{decoyRef}}
	in := input(t, `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/work/proj","tool_name":"Bash","tool_input":{"command":"cat /home/u/decoy/.api_key"}}`)
	d := r.ev.PreToolUse(context.Background(), in)
	if d.Verdict != hook.VerdictDeny {
		t.Fatalf("verdict = %s", d.Verdict)
	}
	if len(r.audit.entries) != 2 {
		t.Fatalf("audit = %+v", r.audit.entries)
	}
	e := r.audit.entries[1]
	if e.Event != "canary" || e.Rule != "canary.decoy-read" || e.Reason != "decoy-read" || e.Verdict != "deny" ||
		e.Preview != decoyRef+" id=cn_abcdefghij path=/home/u/decoy/.api_key" {
		t.Errorf("entry = %+v", e)
	}
	assertAuditHasNoValue(t, r.audit.entries)
}

func TestPreSkipsCanaryAuditForOtherRules(t *testing.T) {
	r := canaryRig(t, newCanary(&fakeSnap{}, nil))
	r.judge.d = policy.Decision{Verdict: policy.Ask, RuleID: "git.x", Refs: []string{decoyRef}}
	r.ev.PreToolUse(context.Background(), input(t, `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/w","tool_name":"Bash","tool_input":{"command":"ls"}}`))
	r.judge.d = policy.Decision{Verdict: policy.Deny, RuleID: "canary.registry-unreadable"}
	r.ev.PreToolUse(context.Background(), input(t, `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/w","tool_name":"Bash","tool_input":{"command":"ls"}}`))
	for _, e := range r.audit.entries {
		if e.Event == "canary" {
			t.Errorf("unexpected canary entry %+v", e)
		}
	}
	r2 := newRig(t)
	r2.judge.d = policy.Decision{Verdict: policy.Deny, RuleID: "canary.decoy-read", Refs: []string{decoyRef}}
	r2.ev.PreToolUse(context.Background(), input(t, `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/w","tool_name":"Bash","tool_input":{"command":"ls"}}`))
	if len(r2.audit.entries) != 1 {
		t.Errorf("no registry, no canary entry: %+v", r2.audit.entries)
	}
}

func assertAuditHasNoValue(t *testing.T, entries []audit.Entry) {
	t.Helper()
	for _, e := range entries {
		if strings.Contains(mustJSON(t, e), decoyValue()) {
			t.Fatalf("audit entry holds the value: %+v", e)
		}
	}
}

func TestStoreLoaderAdaptsAStore(t *testing.T) {
	load := StoreLoader(realTestStore(t))
	snap, err := load()
	if err != nil || snap == nil {
		t.Fatalf("snap=%v err=%v", snap, err)
	}
	if len(snap.Canaries()) != 0 {
		t.Error("an empty registry has no canaries")
	}
}

func TestHostPathWindowsForm(t *testing.T) {
	tests := []struct{ goos, in, want string }{
		{"windows", "/c/Users/me/.api_key", `C:\Users\me\.api_key`},
		{"windows", "/unc/h/s/x", `\\h\s\x`},
		{"windows", "/opt/x", "/opt/x"},
		{"linux", "/c/Users/me", "/c/Users/me"},
	}
	for _, tt := range tests {
		if got := hostPath(tt.goos, tt.in); got != tt.want {
			t.Errorf("hostPath(%q, %q) = %q, want %q", tt.goos, tt.in, got, tt.want)
		}
	}
}
