package cli

import (
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

const (
	runnerShape = "Runner cmd"
	unknownRule = "zaslon.unknown-tool"
)

// classHarness is a person-less client with three days of an unlisted tool
// that asked and ran, always with a command field.
func classHarness(t *testing.T) *harness {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.asking()
	h.env.Platform.StdinKind = "null"
	askAndRunRule(t, h.auditPath(), unknownRule, runnerShape, false, daysBefore(3)...)
	return h
}

func (h *harness) classFile() string { return h.root + "/state/tool-classes.json" }

func (h *harness) preRunner(input string) string {
	h.t.Helper()
	h.stdin(`{"hook_event_name":"PreToolUse","session_id":"live","cwd":"/work/proj","tool_name":"Runner","tool_input":` + input + `,"tool_use_id":"r1"}`)
	h.run("hook", "pre")
	return h.out.String()
}

func TestLearnSuggestsClassifyingAnUnlistedTool(t *testing.T) {
	t.Parallel()
	h := classHarness(t)
	h.run("learn", "--suggest")
	h.mustContain("suggest", h.out.String(), "classify the tool Runner as cmd", "judged like Bash", "zaslon learn --apply ")
	if strings.Contains(h.out.String(), "allow_exact") {
		t.Errorf("a classification was offered as an allow rule: %s", h.out)
	}
	id := h.suggestionID()
	h.run("learn", "--suggest", "--format", "json")
	list, _ := h.doc()["suggestions"].([]any)
	s := list[0].(map[string]any)
	if s["classify"] != "cmd" || s["tool"] != "Runner" || s["rule"] != unknownRule || s["suggested_lifetime_seconds"].(float64) != 0 {
		t.Errorf("suggestion = %v", s)
	}
	h.run("learn", "--suggest", "--format", "allow-exact")
	if strings.Contains(h.out.String(), id) && !strings.Contains(h.out.String(), "no allow_exact form") {
		t.Errorf("allow-exact output: %s", h.out)
	}
}

func TestLearnMatchSuggestsAClassificationForTheCallThatShowsIt(t *testing.T) {
	t.Parallel()
	h := classHarness(t)
	id := h.suggestionID()
	h.stdin(`{"tool_name":"Runner","tool_input":{"cmd":"ls"},"cwd":"/work/proj","session_id":"s1"}`)
	h.run("learn", "--match", "--format", "json")
	m, _ := h.doc()["match"].(map[string]any)
	if m["id"] != id || m["classify"] != "cmd" {
		t.Errorf("match = %v", m)
	}
	// The same tool with input of another shape matches nothing.
	h.stdin(`{"tool_name":"Runner","tool_input":{},"cwd":"/work/proj","session_id":"s1"}`)
	h.run("learn", "--match", "--format", "json")
	if h.out.String() != noMatchJSON {
		t.Errorf("another shape matched: %s", h.out)
	}
	// A subagent's call matches nothing.
	h.stdin(`{"tool_name":"Runner","tool_input":{"cmd":"ls"},"cwd":"/work/proj","session_id":"s1","agent_id":"a1","agent_type":"x"}`)
	h.run("learn", "--match", "--format", "json")
	if h.out.String() != noMatchJSON {
		t.Errorf("a subagent matched: %s", h.out)
	}
}

func TestLearnApplyUIClassifiesAndTheToolIsJudgedLikeItsStandIn(t *testing.T) {
	t.Parallel()
	h := classHarness(t)
	id := h.suggestionID()
	if !strings.Contains(h.preRunner(`{"cmd":"ls"}`), unknownRule) {
		t.Fatalf("the tool did not ask before the classification: %s", h.out)
	}
	h.stdin("")
	if code := h.run("learn", "--apply", id, "--ui-confirmed", "--format", "json"); code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, h.out, h.errb)
	}
	a, _ := h.doc()["approval"].(map[string]any)
	if a["kind"] != "tool-class" || a["suggestion"] != id || a["in_force"] != true || a["shape"] != runnerShape {
		t.Errorf("approval = %v", a)
	}
	h.mustContain("classes file", string(h.fs.files[h.classFile()]), `"v": 1`, `"tool": "Runner"`, `"class": "cmd"`, `"runs": 3`)
	if _, ok := h.fs.files[h.approvalsFile()]; ok {
		t.Error("an approval file was written for a classification")
	}
	h.mustContain("audit", readFile(t, h.auditPath()), `"event":"learn_apply"`, `"confirmed_by":"ui"`, `"reason":"tool-class"`, `"rule":"`+unknownRule+`"`)

	// A harmless command now passes the engine of Bash. A command the rules stop is still stopped.
	if out := h.preRunner(`{"cmd":"ls"}`); strings.Contains(out, `"ask"`) || strings.Contains(out, `"deny"`) {
		t.Errorf("a harmless command still asks: %s", out)
	}
	if out := h.preRunner(`{"cmd":"git push --force origin topic"}`); !strings.Contains(out, testRule) {
		t.Errorf("the rules of Bash did not apply: %s", out)
	}
	// A call that no longer fits asks again and says why.
	for _, in := range []string{`{}`, `{"cmd":"ls","path":"/"}`, `{"script":"x"}`} {
		if out := h.preRunner(in); !strings.Contains(out, unknownRule) || !strings.Contains(out, "classified the tool Runner as cmd") {
			t.Errorf("input %s: %s", in, out)
		}
	}

	// The suggestion is gone from the screens, and the row is listed.
	h.run("learn", "--suggest", "--format", "json")
	if list, _ := h.doc()["suggestions"].([]any); len(list) != 0 {
		t.Errorf("suggestions after applying = %v", list)
	}
	h.stdin(`{"tool_name":"Runner","tool_input":{"cmd":"ls"},"cwd":"/work/proj","session_id":"s1"}`)
	h.run("learn", "--match", "--format", "json")
	if h.out.String() != noMatchJSON {
		t.Errorf("a classified tool matched: %s", h.out)
	}
	h.run("allow", "list")
	h.mustContain("allow list", h.out.String(), "Runner", "classified as cmd")

	// Revoking brings the ask back.
	if code := h.run("allow", "revoke", a["id"].(string)); code != ExitOK {
		t.Fatalf("revoke: %d %s", code, h.errb)
	}
	if !strings.Contains(h.preRunner(`{"cmd":"ls"}`), unknownRule) {
		t.Errorf("the tool does not ask after the revoke: %s", h.out)
	}
	if code := h.run("allow", "revoke", "nope"); code == ExitOK {
		t.Error("an unknown id was revoked")
	}
}

func TestClassificationDoesNotApplyInATaintedSession(t *testing.T) {
	t.Parallel()
	h := classHarness(t)
	id := h.suggestionID()
	if code := h.run("learn", "--apply", id, "--ui-confirmed", "--format", "json"); code != ExitOK {
		t.Fatalf("apply: %d", code)
	}
	markTainted(t, h, "live")
	if out := h.preRunner(`{"cmd":"ls"}`); !strings.Contains(out, unknownRule) || !strings.Contains(out, "untrusted content") {
		t.Errorf("a tainted session used the classification: %s", out)
	}
}

func TestLearnClassificationHeldBackCases(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		shape string
		taint bool
		want  string
	}{
		{"tainted session", runnerShape, true, "untrusted content"},
		{"input that fits no class", "Runner other", false, "cannot judge"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			askAndRunRule(t, h.auditPath(), unknownRule, tt.shape, tt.taint, daysBefore(4)...)
			h.run("learn", "--suggest")
			h.mustContain("suggest", h.out.String(), "held back", tt.want)
			if strings.Contains(h.out.String(), "zaslon learn --apply") {
				t.Errorf("suggested: %s", h.out)
			}
		})
	}
}

func TestLearnApplyClassificationTerminalAsksAndIsRefusedForAgents(t *testing.T) {
	t.Parallel()
	h := classHarness(t)
	id := h.suggestionID()
	h.vars["CLAUDECODE"] = "1"
	if code := h.run("learn", "--apply", id); code != ExitFail {
		t.Errorf("apply in an agent session: %d", code)
	}
	delete(h.vars, "CLAUDECODE")
	h.env.Tty = nil
	if code := h.run("learn", "--apply", id); code != ExitFail {
		t.Errorf("apply without a terminal: %d", code)
	}
	if _, ok := h.fs.files[h.classFile()]; ok {
		t.Fatal("a classification exists before any confirmation")
	}
	h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("y\n")), nil }
	if code := h.run("learn", "--apply", id); code != ExitOK {
		t.Fatalf("apply: %d %s", code, h.errb)
	}
	h.mustContain("classes file", string(h.fs.files[h.classFile()]), `"tool": "Runner"`)
}

func TestLearnApplyClassificationUsesTheRateLimitOfLearnedApprovals(t *testing.T) {
	t.Parallel()
	h := classHarness(t)
	id := h.suggestionID()
	for i := 0; i < 5; i++ {
		if code := h.run("learn", "--apply", id, "--ui-confirmed", "--format", "json"); code != ExitOK {
			t.Fatalf("apply %d: %d %s", i, code, h.out)
		}
		// A classified tool is no longer suggested, so each round starts from a revoke.
		cid := h.doc()["approval"].(map[string]any)["id"].(string)
		if code := h.run("allow", "revoke", cid); code != ExitOK {
			t.Fatalf("revoke %d: %d", i, code)
		}
	}
	if code := h.run("learn", "--apply", id, "--ui-confirmed", "--format", "json"); code != ExitFail || h.errorCode() != "rate_limited" {
		t.Errorf("sixth apply: %d %s", code, h.out)
	}
}

// markTainted records that a session saw untrusted content.
func markTainted(t *testing.T, h *harness, session string) {
	t.Helper()
	store, err := taint.Open(filepath.Join(h.root, "state"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Mark(session, taint.Source{Kind: taint.KindWeb, Ref: "WebFetch", Tier: taint.TierUntrusted}); err != nil {
		t.Fatal(err)
	}
}

// The classification file is guard state the agent cannot write, see the
// selfprotect pack. A binary that does not know the file never reads it.
func TestOlderBinaryIgnoresTheFileAndKeepsAsking(t *testing.T) {
	t.Parallel()
	h := classHarness(t)
	id := h.suggestionID()
	if code := h.run("learn", "--apply", id, "--ui-confirmed", "--format", "json"); code != ExitOK {
		t.Fatal(code)
	}
	// A file of a newer format is not read: the tool asks again.
	h.fs.files[h.classFile()] = []byte(`{"v":2,"classes":[{"id":"a","tool":"Runner","class":"cmd"}]}`)
	if !strings.Contains(h.preRunner(`{"cmd":"ls"}`), unknownRule) {
		t.Errorf("a newer file was read: %s", h.out)
	}
	delete(h.fs.files, h.classFile())
	if !strings.Contains(h.preRunner(`{"cmd":"ls"}`), unknownRule) {
		t.Errorf("no file, no classification: %s", h.out)
	}
}
