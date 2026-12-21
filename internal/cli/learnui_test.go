package cli

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/learn"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/version"
)

const (
	forceCall   = `{"tool_name":"Bash","tool_input":{"command":"git push --force origin main"},"cwd":"/work/proj","session_id":"sess1"}`
	noMatchJSON = `{"schema":1,"match":null}` + "\n"
)

// uiHarness is a world with three days of an ask that ran, a person-less
// client (null stdin) and a fake engine that asks for the force push.
func uiHarness(t *testing.T) *harness {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.asking()
	h.env.Platform.StdinKind = "null"
	askAndRun(t, h.auditPath(), learnShape, false, daysBefore(3)...)
	return h
}

// doc decodes the last output as a generic document.
func (h *harness) doc() map[string]any {
	h.t.Helper()
	var m map[string]any
	if err := json.Unmarshal(h.out.Bytes(), &m); err != nil {
		h.t.Fatalf("not JSON: %v\n%s", err, h.out)
	}
	return m
}

// suggestionID returns the id of the one suggestion.
func (h *harness) suggestionID() string {
	h.t.Helper()
	if code := h.run("learn", "--suggest", "--format", "json"); code != ExitOK {
		h.t.Fatalf("suggest: %d %s", code, h.errb)
	}
	list, _ := h.doc()["suggestions"].([]any)
	if len(list) != 1 {
		h.t.Fatalf("suggestions = %v", list)
	}
	return list[0].(map[string]any)["id"].(string)
}

func (h *harness) errorCode() string {
	h.t.Helper()
	e, _ := h.doc()["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

func TestLearnSuggestJSONGolden(t *testing.T) {
	t.Parallel()
	h := uiHarness(t)
	if code := h.run("learn", "--suggest", "--format", "json"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	golden(t, "learn_suggest_json.golden", h.out.String())
	// The id is the same on every run: the rule, shape and project make it.
	first := h.suggestionID()
	if second := h.suggestionID(); first != second {
		t.Errorf("id changed: %s then %s", first, second)
	}
}

func TestLearnSuggestJSONIsEmptyListNotNull(t *testing.T) {
	t.Parallel()
	h := uiHarness(t)
	h.run("learn", "--suggest", "--format", "json")
	h2 := newHarness(t)
	h2.asking()
	askAndRun(t, h2.auditPath(), learnShape, false, daysBefore(1)...)
	if code := h2.run("learn", "--suggest", "--format", "json"); code != ExitOK || h2.out.String() != `{"schema":1,"suggestions":[]}`+"\n" {
		t.Errorf("exit %d: %q", code, h2.out)
	}
}

func TestLearnMatch(t *testing.T) {
	t.Parallel()
	h := uiHarness(t)
	id := h.suggestionID()
	h.stdin(forceCall)
	if code := h.run("learn", "--match", "--format", "json"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	m, _ := h.doc()["match"].(map[string]any)
	if m["id"] != id || m["rule"] != testRule || m["pack"] != "git" || m["tool"] != "Bash" {
		t.Errorf("match = %v", m)
	}
	h.stdin(forceCall)
	h.run("learn", "--match", "--format", "json")
	golden(t, "learn_match_json.golden", h.out.String())
	if _, err := h.fs.ReadFile(filepath.Join(h.root, "state", "learn-index.json")); err != nil {
		t.Errorf("no index was kept: %v", err)
	}
}

func TestLearnMatchNoMatchCases(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(*harness)
		call  string
	}{
		{"another command", nil, `{"tool_name":"Bash","tool_input":{"command":"git status"},"cwd":"/work/proj","session_id":"s"}`},
		{"another project", nil, strings.Replace(forceCall, "/work/proj", "/elsewhere", 1)},
		{"command without a shape", nil, `{"tool_name":"Bash","tool_input":{"command":"git push --force origin main && ls"},"cwd":"/work/proj","session_id":"s"}`},
		{"a subagent", nil, strings.Replace(forceCall, `"session_id"`, `"agent_id":"a1","session_id"`, 1)},
		{"tainted session", func(h *harness) {
			store, err := taint.Open(filepath.Join(h.root, "state"))
			if err != nil {
				t.Fatal(err)
			}
			if err := store.Mark("sess1", taint.Source{Kind: taint.KindWeb, Ref: "WebFetch", Tier: taint.TierUntrusted}); err != nil {
				t.Fatal(err)
			}
		}, forceCall},
		{"guard rule", func(h *harness) {
			h.judge.decide = func(policy.Call, taint.State) policy.Decision {
				return policy.Decision{Verdict: policy.Ask, RuleID: "selfprotect.guard-files"}
			}
		}, forceCall},
		{"deny", func(h *harness) {
			h.judge.decide = func(policy.Call, taint.State) policy.Decision {
				return policy.Decision{Verdict: policy.Deny, RuleID: testRule}
			}
		}, forceCall},
		{"engine not built", func(h *harness) { h.env.Engine = nil }, forceCall},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := uiHarness(t)
			if tt.setup != nil {
				tt.setup(h)
			}
			h.stdin(tt.call)
			if code := h.run("learn", "--match", "--format", "json"); code != ExitOK || h.out.String() != noMatchJSON {
				t.Errorf("exit %d: %q", code, h.out)
			}
		})
	}
}

func TestLearnMatchHoldsBackWhatSuggestHolds(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.asking()
	h.env.Platform.StdinKind = "null"
	askAndRun(t, h.auditPath(), learnShape, false, daysBefore(2)...) // too few
	h.stdin(forceCall)
	if code := h.run("learn", "--match", "--format", "json"); code != ExitOK || h.out.String() != noMatchJSON {
		t.Errorf("a pattern without enough evidence matched: %q", h.out)
	}
	h = newHarness(t)
	h.asking()
	askAndRun(t, h.auditPath(), learnShape, true, daysBefore(4)...) // tainted asks
	h.stdin(forceCall)
	if code := h.run("learn", "--match", "--format", "json"); code != ExitOK || h.out.String() != noMatchJSON {
		t.Errorf("a pattern from a tainted session matched: %q", h.out)
	}
}

func TestLearnMatchBadInput(t *testing.T) {
	t.Parallel()
	for _, in := range []string{"", "not json", `[]`, `{"tool_name":"Bash"}`, `{"tool_name":"Bash","session_id":"s","tool_input":"x"}`, forceCall + forceCall} {
		h := uiHarness(t)
		h.stdin(in)
		if code := h.run("learn", "--match", "--format", "json"); code != ExitFail || h.errorCode() != learn.CodeBadInput {
			t.Errorf("input %q: exit %d, %s", in, code, h.out)
		}
	}
}

func TestLearnMatchSeesAppendedEntriesThroughTheIndex(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.asking()
	askAndRun(t, h.auditPath(), learnShape, false, daysBefore(2)...)
	h.stdin(forceCall)
	h.run("learn", "--match", "--format", "json")
	if h.out.String() != noMatchJSON {
		t.Fatalf("two days matched: %s", h.out)
	}
	askAndRun(t, h.auditPath(), learnShape, false, daysBefore(3)[2:]...)
	h.stdin(forceCall)
	h.run("learn", "--match", "--format", "json")
	if h.out.String() == noMatchJSON {
		t.Errorf("the third day did not reach the index: %s", h.out)
	}
}

func TestLearnApplyUI(t *testing.T) {
	t.Parallel()
	h := uiHarness(t)
	id := h.suggestionID()
	h.stdin("")
	if code := h.run("learn", "--apply", id, "--ui-confirmed", "--format", "json"); code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, h.out, h.errb)
	}
	a, _ := h.doc()["approval"].(map[string]any)
	if a["kind"] != "learned" || a["suggestion"] != id || a["in_force"] != true || a["project"] != "/work/proj" {
		t.Errorf("approval = %v", a)
	}
	file := string(h.fs.files[h.approvalsFile()])
	h.mustContain("approvals file", file, `"kind": "learned"`, `"basis"`, `"suggestion": "`+id+`"`, `"runs": 3`)
	// 14 days from the fixed clock.
	h.mustContain("approvals file", file, `"expires": "2026-12-15T12:00:00Z"`)
	log := readFile(t, h.auditPath())
	h.mustContain("audit", log, `"event":"learn_apply"`, `"confirmed_by":"ui"`, `"approval":"`+a["id"].(string)+`"`)

	if code := h.run("learn", "--list", "--format", "json"); code != ExitOK {
		t.Fatalf("list: %d", code)
	}
	list, _ := h.doc()["approvals"].([]any)
	if len(list) != 1 {
		t.Errorf("list = %s", h.out)
	}
	if code := h.run("allow", "list"); code != ExitOK {
		t.Fatal(code)
	}
	h.mustContain("allow list", h.out.String(), "(learned)")
	if code := h.run("allow", "revoke", a["id"].(string)); code != ExitOK {
		t.Fatalf("revoke: %d", code)
	}
}

func TestLearnApplyUIRefusals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(*harness)
		id    string
		want  string
	}{
		{"agent marker", func(h *harness) { h.vars["CLAUDECODE"] = "1" }, "", learn.CodeRefusedAgent},
		{"pipe on stdin", func(h *harness) { h.env.Platform.StdinKind = "pipe" }, "", learn.CodeRefusedStdin},
		{"file on stdin", func(h *harness) { h.env.Platform.StdinKind = "file" }, "", learn.CodeRefusedStdin},
		{"unknown stdin", func(h *harness) { h.env.Platform.StdinKind = "" }, "", learn.CodeRefusedStdin},
		{"hook as parent", func(h *harness) {
			h.env.ParentCommand = func() string { return "/usr/local/bin/zaslon hook pre" }
		}, "", learn.CodeRefusedHook},
		{"audit off", func(h *harness) { h.setConfig("audit:\n  enabled: false\n") }, "", learn.CodeAuditOff},
		{"unknown id", nil, "deadbeef", learn.CodeNotValid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := uiHarness(t)
			id := tt.id
			if id == "" {
				id = h.suggestionID()
			}
			if tt.setup != nil {
				tt.setup(h)
			}
			if code := h.run("learn", "--apply", id, "--ui-confirmed", "--format", "json"); code != ExitFail || h.errorCode() != tt.want {
				t.Fatalf("exit %d: %s", code, h.out)
			}
			if _, ok := h.fs.files[h.approvalsFile()]; ok {
				t.Error("a refused apply left an approval")
			}
		})
	}
}

func TestLearnApplyUIHookParentOnlyByName(t *testing.T) {
	t.Parallel()
	for cmd, want := range map[string]bool{
		"/usr/local/bin/zaslon hook pre": true, "zaslon hook post --timeout 2s": true, "/Applications/Popup.app/Contents/MacOS/Popup": false,
		"zaslon doctor": false, "": false, "/bin/zsh -c zaslon-hook": false,
	} {
		if got := isHookCommand(cmd); got != want {
			t.Errorf("isHookCommand(%q) = %v", cmd, got)
		}
	}
}

func TestLearnApplyUIRechecksEvidenceFromTheLog(t *testing.T) {
	t.Parallel()
	h := uiHarness(t)
	id := h.suggestionID()
	// A planted index that vouches for a pattern the log does not hold.
	h.fs.files[filepath.Join(h.root, "state", "learn-index.json")] = []byte(`{"v":1,"binary":"x","rotated":[],"pos":{"offset":0,"last_hash":""},"asks":[]}`)
	// The log loses the evidence: a fresh log with one run only.
	h2 := newHarness(t)
	h2.asking()
	h2.env.Platform.StdinKind = "null"
	askAndRun(t, h2.auditPath(), learnShape, false, daysBefore(1)...)
	h2.fs.files[filepath.Join(h2.root, "state", "learn-index.json")] = h.fs.files[filepath.Join(h.root, "state", "learn-index.json")]
	if code := h2.run("learn", "--apply", id, "--ui-confirmed", "--format", "json"); code != ExitFail || h2.errorCode() != learn.CodeNotValid {
		t.Fatalf("exit %d: %s", code, h2.out)
	}
	if _, ok := h2.fs.files[h2.approvalsFile()]; ok {
		t.Error("an approval exists without evidence")
	}
}

func TestLearnApplyUIPlantedIndexCannotCreateAMatchOrAnApproval(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.asking()
	h.env.Platform.StdinKind = "null"
	askAndRun(t, h.auditPath(), learnShape, false, daysBefore(1)...) // one day of evidence
	// Valid for the binary version of this process, with forged asks.
	var asks []learn.Ask
	for i := 0; i < 6; i++ {
		asks = append(asks, learn.Ask{Time: daysBefore(6)[i].Format(time.RFC3339Nano), Rule: testRule, Shape: learnShape, Project: "/work/proj", Session: "f", ToolUse: "t" + string(rune('a'+i)), Ran: true})
	}
	idx := learn.Index{Version: learn.IndexVersion, Binary: version.Version, Rotated: []string{}, Asks: asks}
	data, _ := json.Marshal(idx)
	h.fs.files[filepath.Join(h.root, "state", "learn-index.json")] = data
	id := learn.SuggestionID(testRule, learnShape, "/work/proj", 8)
	if code := h.run("learn", "--apply", id, "--ui-confirmed", "--format", "json"); code != ExitFail || h.errorCode() != learn.CodeNotValid {
		t.Fatalf("a forged index created an approval path: exit %d %s", code, h.out)
	}
	h.stdin(forceCall)
	if code := h.run("learn", "--match", "--format", "json"); code != ExitOK || h.out.String() != noMatchJSON {
		t.Fatalf("a forged index put a suggestion on the screen: exit %d %s", code, h.out)
	}
	if _, ok := h.fs.files[h.approvalsFile()]; ok {
		t.Fatal("an approval exists")
	}
}

func TestLearnApplyUIRateLimit(t *testing.T) {
	t.Parallel()
	h := uiHarness(t)
	// Six different patterns with evidence.
	for i := 0; i < 6; i++ {
		shape := "Bash git push --force origin <arg> n" + string(rune('a'+i))
		askAndRun(t, h.auditPath(), shape, false, daysBefore(3)...)
	}
	if code := h.run("learn", "--suggest", "--format", "json"); code != ExitOK {
		t.Fatal(code)
	}
	var ids []string
	for _, s := range h.doc()["suggestions"].([]any) {
		ids = append(ids, s.(map[string]any)["id"].(string))
	}
	if len(ids) < 6 {
		t.Fatalf("ids = %v", ids)
	}
	for i, id := range ids[:5] {
		if code := h.run("learn", "--apply", id, "--ui-confirmed", "--format", "json"); code != ExitOK {
			t.Fatalf("apply %d: %d %s", i, code, h.out)
		}
	}
	if code := h.run("learn", "--apply", ids[5], "--ui-confirmed", "--format", "json"); code != ExitFail || h.errorCode() != learn.CodeRateLimited {
		t.Fatalf("sixth apply: %d %s", code, h.out)
	}
	// A day later the limit forgets the first five. The log stamps its entries
	// with the real clock, so the test moves past it.
	h.env.Now = func() time.Time { return time.Now().UTC().Add(25 * time.Hour) }
	if code := h.run("learn", "--apply", ids[5], "--ui-confirmed", "--format", "json"); code != ExitOK {
		t.Fatalf("after a day: %d %s", code, h.out)
	}
}

func TestLearnApplyTerminalPathStillWorksAndJSONNeedsTheFlag(t *testing.T) {
	t.Parallel()
	h := uiHarness(t)
	id := h.suggestionID()
	if code := h.run("learn", "--apply", id, "--format", "json"); code != ExitUsage {
		t.Errorf("json without --ui-confirmed: %d", code)
	}
	if code := h.run("learn", "--suggest", "--ui-confirmed"); code != ExitUsage {
		t.Errorf("--ui-confirmed without --apply: %d", code)
	}
	if code := h.run("learn", "--match"); code != ExitUsage {
		t.Errorf("--match without json: %d", code)
	}
	if code := h.run("learn", "--for", "1h"); code != ExitUsage {
		t.Errorf("--for without --dismiss: %d", code)
	}
}

func TestLearnDismiss(t *testing.T) {
	t.Parallel()
	h := uiHarness(t)
	id := h.suggestionID()
	h.vars["CLAUDECODE"] = "1"
	if code := h.run("learn", "--dismiss", id, "--format", "json"); code != ExitFail || h.errorCode() != learn.CodeRefusedAgent {
		t.Errorf("agent dismissed: %d %s", code, h.out)
	}
	delete(h.vars, "CLAUDECODE")
	if code := h.run("learn", "--dismiss", "nope", "--format", "json"); code != ExitFail || h.errorCode() != learn.CodeUnknown {
		t.Errorf("unknown: %d %s", code, h.out)
	}
	if code := h.run("learn", "--dismiss", id, "--format", "json"); code != ExitOK {
		t.Fatalf("dismiss: %d %s", code, h.out)
	}
	h.run("learn", "--suggest", "--format", "json")
	if h.out.String() != `{"schema":1,"suggestions":[]}`+"\n" {
		t.Errorf("a dismissed suggestion is still shown: %s", h.out)
	}
	h.stdin(forceCall)
	h.run("learn", "--match", "--format", "json")
	if h.out.String() != noMatchJSON {
		t.Errorf("a dismissed suggestion matched: %s", h.out)
	}
	if code := h.run("learn", "--apply", id, "--ui-confirmed", "--format", "json"); code != ExitFail || h.errorCode() != learn.CodeDismissed {
		t.Errorf("apply of a dismissed suggestion: %d %s", code, h.out)
	}
	h.run("learn", "--list", "--format", "json")
	d, _ := h.doc()["dismissed"].([]any)
	if len(d) != 1 || d[0].(map[string]any)["active"] != true {
		t.Errorf("list = %s", h.out)
	}
	if code := h.run("learn", "--undismiss", id, "--format", "json"); code != ExitOK {
		t.Fatalf("undismiss: %d", code)
	}
	if code := h.run("learn", "--undismiss", id, "--format", "json"); code != ExitFail || h.errorCode() != learn.CodeNotDismissed {
		t.Errorf("second undismiss: %d", code)
	}
	if h.suggestionID() != id {
		t.Error("the suggestion did not return")
	}
}

func TestLearnDismissForAWhile(t *testing.T) {
	t.Parallel()
	h := uiHarness(t)
	id := h.suggestionID()
	if code := h.run("learn", "--dismiss", id, "--for", "24h", "--format", "json"); code != ExitOK {
		t.Fatalf("dismiss: %d", code)
	}
	h.env.Now = func() time.Time { return time.Date(2026, 12, 2, 12, 1, 0, 0, time.UTC) }
	if h.suggestionID() != id {
		t.Error("the dismissal did not end")
	}
}

// TestLearnedApprovalLowersAnAskAndStopsWhenRulesChange runs the whole chain
// through the hook: apply, an allowed call, then a changed rules basis.
func TestLearnedApprovalLowersAnAskAndStopsWhenRulesChange(t *testing.T) {
	h := uiHarness(t)
	id := h.suggestionID()
	if code := h.run("learn", "--apply", id, "--ui-confirmed", "--format", "json"); code != ExitOK {
		t.Fatalf("apply: %d %s", code, h.out)
	}
	pre := `{"hook_event_name":"PreToolUse","session_id":"live","cwd":"/work/proj","tool_name":"Bash","tool_input":{"command":"git push --force origin topic"},"tool_use_id":"x1"}`
	h.stdin(pre)
	h.run("hook", "pre")
	if strings.Contains(h.out.String(), `"ask"`) {
		t.Fatalf("a learned approval did not lower the ask: %s", h.out)
	}
	defer func(v string) { setVersionForTest(v) }(setVersionForTest("9.9.9"))
	h.stdin(pre)
	h.run("hook", "pre")
	if !strings.Contains(h.out.String(), `"ask"`) {
		t.Errorf("a learned approval survived a change of the rules: %s", h.out)
	}
	h.run("allow", "list")
	h.mustContain("allow list", h.out.String(), "not in force")
}

func TestLearnedApprovalNeverLowersATaintedSessionOrAGuardRule(t *testing.T) {
	t.Parallel()
	h := uiHarness(t)
	id := h.suggestionID()
	if code := h.run("learn", "--apply", id, "--ui-confirmed", "--format", "json"); code != ExitOK {
		t.Fatalf("apply: %d", code)
	}
	store, err := taint.Open(filepath.Join(h.root, "state"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Mark("tainted", taint.Source{Kind: taint.KindWeb, Ref: "WebFetch", Tier: taint.TierUntrusted}); err != nil {
		t.Fatal(err)
	}
	pre := `{"hook_event_name":"PreToolUse","session_id":"tainted","cwd":"/work/proj","tool_name":"Bash","tool_input":{"command":"git push --force origin topic"},"tool_use_id":"x2"}`
	h.stdin(pre)
	h.run("hook", "pre")
	if !strings.Contains(h.out.String(), `"ask"`) && !strings.Contains(h.out.String(), `"deny"`) {
		t.Errorf("a tainted session was lowered: %s", h.out)
	}
	h.judge.decide = func(policy.Call, taint.State) policy.Decision {
		return policy.Decision{Verdict: policy.Ask, RuleID: "selfprotect.guard-files"}
	}
	h.stdin(strings.Replace(pre, "tainted", "clean", 1))
	h.run("hook", "pre")
	if !strings.Contains(h.out.String(), `"ask"`) {
		t.Errorf("a guard rule was lowered: %s", h.out)
	}
}

func TestParseMatchInput(t *testing.T) {
	t.Parallel()
	good := []string{forceCall, `{"hook_event_name":"PreToolUse","tool_name":"WebFetch","tool_input":{"url":"https://example.com"},"session_id":"s","cwd":"/x","project_dir":"/y"}`}
	for _, in := range good {
		if _, err := parseMatchInput(strings.NewReader(in)); err != nil {
			t.Errorf("%s: %v", in, err)
		}
	}
	for _, in := range []string{"", "{", `{"tool_name":1}`, `{"tool_name":"Bash"}`, `{"session_id":"s"}`, strings.Repeat("a", 2<<20)} {
		if _, err := parseMatchInput(strings.NewReader(in)); err == nil {
			t.Errorf("%.40q accepted", in)
		}
	}
}

func FuzzParseMatchInput(f *testing.F) {
	for _, seed := range []string{forceCall, "", "{}", `{"tool_name":"Bash","session_id":"s","tool_input":{"command":"ls"}}`, `{"hook_event_name":null}`, "[]", `{"tool_name":"Bash","session_id":"s","tool_input":[1,2]}`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in string) {
		got, err := parseMatchInput(strings.NewReader(in))
		if err == nil && (got.ToolName == "" || got.SessionID == "") {
			t.Fatalf("accepted a call without tool or session: %q", in)
		}
	})
}

// setVersionForTest sets the version of the binary and returns the old one.
func setVersionForTest(v string) string {
	old := version.Version
	version.Version = v
	return old
}
