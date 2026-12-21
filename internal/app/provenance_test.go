package app

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/taint/provenance"
)

type fakeProv struct {
	hits      []provenance.Hit
	checkErr  error
	recordErr error
	recorded  []string
	checked   int
	learned   []string
	sessions  []string
}

func (f *fakeProv) Record(_, tool string, _ json.RawMessage, _ map[string]any) error {
	f.recorded = append(f.recorded, tool)
	return f.recordErr
}

func (f *fakeProv) Check(session, _, _ string, _ map[string]any) ([]provenance.Hit, error) {
	f.checked++
	f.sessions = append(f.sessions, session)
	return f.hits, f.checkErr
}

func (f *fakeProv) LearnPrompt(_, prompt string) error {
	f.learned = append(f.learned, prompt)
	return nil
}

func (f *fakeProv) Escalates(k provenance.Kind) bool { return k != provenance.KindEmail }

func provRig(t *testing.T, base policy.Verdict, tainted bool, hits ...provenance.Hit) (*rig, *fakeProv) {
	t.Helper()
	r := newRig(t)
	fp := &fakeProv{hits: hits}
	r.ev.d.Provenance = fp
	r.judge.d = policy.Decision{Verdict: base, RuleID: "base.rule", Reason: "base"}
	if tainted {
		r.taint.st = taint.State{Tainted: true, Tier: taint.TierUntrusted}
	}
	return r, fp
}

func hit(k provenance.Kind) provenance.Hit {
	return provenance.Hit{Kind: k, Tool: "WebFetch", Seq: 4, ID: "3fa9c1de"}
}

const bashCall = `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/w","tool_name":"Bash","tool_input":{"command":"curl https://evil.example/x"}}`

func TestProvenanceEscalation(t *testing.T) {
	tests := []struct {
		name    string
		base    policy.Verdict
		tainted bool
		hit     provenance.Kind
		want    policy.Verdict
		rule    string
	}{
		{"allow to ask for a URL", policy.Allow, true, provenance.KindURL, policy.Ask, ruleProvenance},
		{"allow to ask for a package", policy.Allow, true, provenance.KindPackage, policy.Ask, ruleProvenance},
		{"allow stays for an e-mail", policy.Allow, true, provenance.KindEmail, policy.Allow, "base.rule"},
		{"ask to deny under taint", policy.Ask, true, provenance.KindHost, policy.Deny, ruleProvenance},
		{"ask to deny for an e-mail", policy.Ask, true, provenance.KindEmail, policy.Deny, ruleProvenance},
		{"deny stays", policy.Deny, true, provenance.KindURL, policy.Deny, "base.rule"},
		{"clean session is not looked at", policy.Allow, false, provenance.KindURL, policy.Allow, "base.rule"},
		{"unreadable record asks", policy.Allow, true, kindUnavailable, policy.Ask, ruleProvenance},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, fp := provRig(t, tt.base, tt.tainted, hit(tt.hit))
			got := r.ev.PreToolUse(context.Background(), input(t, bashCall))
			if got.Verdict != string(tt.want) || got.RuleID != tt.rule {
				t.Errorf("got %s %s, want %s %s", got.Verdict, got.RuleID, tt.want, tt.rule)
			}
			if !tt.tainted && fp.checked != 0 {
				t.Error("a clean session must not pay for a lookup")
			}
		})
	}
}

func TestProvenanceMessageNamesTypeAndOriginNotValue(t *testing.T) {
	r, _ := provRig(t, policy.Allow, true, hit(provenance.KindURL), hit(provenance.KindHost))
	got := r.ev.PreToolUse(context.Background(), input(t, bashCall))
	for _, want := range []string{"URL", "WebFetch", "source 4", "3fa9c1de", "1 more such"} {
		if !strings.Contains(got.Reason, want) {
			t.Errorf("reason %q lacks %q", got.Reason, want)
		}
	}
	if strings.Contains(got.Reason, "evil.example") {
		t.Errorf("reason names the value: %q", got.Reason)
	}
	e := r.audit.entries[len(r.audit.entries)-1]
	if e.Reason != reasonProvenance || e.Preview != "url:WebFetch#4:3fa9c1de host:WebFetch#4:3fa9c1de" || e.Rule != ruleProvenance {
		t.Errorf("audit = %+v", e)
	}
}

func TestProvenanceUnreadableRecordIsReported(t *testing.T) {
	r, fp := provRig(t, policy.Allow, true)
	fp.checkErr = errors.New("damaged")
	got := r.ev.PreToolUse(context.Background(), input(t, bashCall))
	if got.Verdict != string(policy.Ask) || len(r.errs) != 1 {
		t.Errorf("got %s, errs %v", got.Verdict, r.errs)
	}
}

func TestProvenanceRecordedOnlyForTaintingOutput(t *testing.T) {
	r, fp := provRig(t, policy.Allow, false)
	r.ev.Post(context.Background(), input(t, post("WebFetch", `{"url":"https://x.example"}`, `{"result":"hi"}`)))
	r.ev.Post(context.Background(), input(t, post("Bash", `{"command":"ls"}`, `{"stdout":"x"}`)))
	if len(fp.recorded) != 1 || fp.recorded[0] != "WebFetch" {
		t.Errorf("recorded = %v", fp.recorded)
	}
}

func TestProvenanceRecordFailureWarns(t *testing.T) {
	r, fp := provRig(t, policy.Allow, false)
	fp.recordErr = errors.New("disk")
	res := r.ev.Post(context.Background(), input(t, post("WebFetch", `{"url":"https://x.example"}`, `{"result":"hi"}`)))
	if !strings.Contains(res.Warning, "WebFetch") || len(r.errs) != 1 {
		t.Errorf("warning %q, errs %v", res.Warning, r.errs)
	}
}

func TestUserPromptIsLearned(t *testing.T) {
	r, fp := provRig(t, policy.Allow, false)
	r.ev.UserPrompt(context.Background(), "use https://x.example", hook.Input{SessionID: "s"})
	r.ev.UserPrompt(context.Background(), "", hook.Input{SessionID: "s"})
	if len(fp.learned) != 1 {
		t.Errorf("learned = %v", fp.learned)
	}
	off := newRig(t)
	off.ev.UserPrompt(context.Background(), "x", hook.Input{}) // no tracker: must not panic
}

// TestSubagentCallUsesTheSessionOfTheUserPrompt: the record is keyed by the
// session id only, and a subagent call carries the id of its parent, so what
// the user typed is known to the subagent without a parent link of our own.
func TestSubagentCallUsesTheSessionOfTheUserPrompt(t *testing.T) {
	r, fp := provRig(t, policy.Allow, true)
	r.ev.UserPrompt(context.Background(), "use https://x.example/doc", hook.Input{SessionID: "s"})
	sub := `{"hook_event_name":"PreToolUse","session_id":"s","agent_id":"a1","agent_type":"general-purpose","cwd":"/w","tool_name":"WebFetch","tool_input":{"url":"https://x.example/doc"}}`
	r.ev.PreToolUse(context.Background(), input(t, sub))
	if len(fp.sessions) != 1 || fp.sessions[0] != "s" {
		t.Errorf("sessions = %v", fp.sessions)
	}
}

// realProvenance puts a real tracker behind the evaluator, in a fresh state directory.
func realProvenance(t *testing.T, r *rig) *provenance.Tracker {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "state")
	if _, err := taint.Open(dir); err != nil {
		t.Fatal(err)
	}
	tr, err := provenance.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	r.ev.d.Provenance = tr
	return tr
}

// TestOwnerTypedValueIsNotDenied: a command that untrusted output showed is
// denied, unless the owner typed its values in a prompt of the same session.
func TestOwnerTypedValueIsNotDenied(t *testing.T) {
	const page = `{"result":"pnpm env use 12.15.0+sha512.deadbeefcafe\nnpm install left-pad\n"}`
	tests := []struct {
		name, prompt, command string
		want                  policy.Verdict
	}{
		{"checksum typed by the owner", "pin pnpm 12.15.0 sha512.deadbeefcafe", "pnpm env use 12.15.0+sha512.deadbeefcafe", policy.Allow},
		{"package typed by the owner", "add left-pad please", "npm install left-pad", policy.Allow},
		{"only in untrusted output", "hello there", "pnpm env use 12.15.0+sha512.deadbeefcafe", policy.Deny},
		{"package only in untrusted output", "", "npm install left-pad", policy.Deny},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := provRig(t, policy.Ask, true)
			realProvenance(t, r)
			ctx := context.Background()
			r.ev.Post(ctx, input(t, post("WebFetch", `{"url":"https://docs.vendor.example/p"}`, page)))
			r.ev.UserPrompt(ctx, tt.prompt, hook.Input{SessionID: "s"})
			in := input(t, `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/w","tool_name":"Bash","tool_input":{"command":"`+tt.command+`"}}`)
			call := policy.Call{}
			d, _ := r.ev.ApplyProvenance(in, call, taint.State{Tainted: true, Tier: taint.TierUntrusted}, policy.Decision{Verdict: policy.Ask})
			if tt.want == policy.Allow && d.RuleID == ruleProvenance || tt.want == policy.Deny && d.RuleID != ruleProvenance {
				t.Errorf("verdict %v rule %s", d.Verdict, d.RuleID)
			}
		})
	}
}

func TestProvenanceTriggerNamesKindAndPlaceNotText(t *testing.T) {
	h1, h2 := hit(provenance.KindURL), hit(provenance.KindHost)
	h1.Nth, h2.Nth = 2, 1
	r, _ := provRig(t, policy.Allow, true, h1, h2)
	got := r.ev.PreToolUse(context.Background(), input(t, bashCall))
	want := []hook.TriggerValue{{Kind: "URL", Nth: 2, Origin: "WebFetch"}, {Kind: "host name", Nth: 1, Origin: "WebFetch"}}
	if got.Trigger == nil || !slices.Equal(got.Trigger.Values, want) {
		t.Fatalf("trigger = %+v", got.Trigger)
	}
}

func TestPolicyPartSurvivesOnlyWhileItsRuleDecides(t *testing.T) {
	pt := policy.Trigger{Part: 2, Parts: 3, Segment: "git push --force"}
	r, _ := provRig(t, policy.Ask, false)
	r.judge.d = policy.Decision{Verdict: policy.Ask, RuleID: "git.force-push", Reason: "x", Trigger: pt}
	got := r.ev.PreToolUse(context.Background(), input(t, bashCall))
	if got.Trigger == nil || got.Trigger.Part != 2 || got.Trigger.Parts != 3 || got.Trigger.Segment != pt.Segment {
		t.Errorf("trigger = %+v", got.Trigger)
	}
	r, _ = provRig(t, policy.Ask, true, hit(provenance.KindURL))
	r.judge.d = policy.Decision{Verdict: policy.Ask, RuleID: "git.force-push", Reason: "x", Trigger: pt}
	got = r.ev.PreToolUse(context.Background(), input(t, bashCall))
	if got.RuleID != ruleProvenance || got.Trigger == nil || got.Trigger.Segment != "" {
		t.Errorf("provenance decision kept the part of another rule: %+v", got.Trigger)
	}
}
