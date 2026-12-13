package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/toolclass"
)

type fakeClasses struct {
	entries map[string]toolclass.Entry
	err     error
}

func (f fakeClasses) Lookup(tool string) (toolclass.Entry, bool, error) {
	e, ok := f.entries[tool]
	return e, ok, f.err
}

func classRig(t *testing.T, entries map[string]toolclass.Entry) *rig {
	t.Helper()
	r := newRig(t)
	cfg, err := toolclass.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	r.ev.d.ToolClasses = &ToolClasses{Config: cfg, Source: fakeClasses{entries: entries}}
	return r
}

func runnerAs(class string) map[string]toolclass.Entry {
	return map[string]toolclass.Entry{"Runner": {ID: "c1", Tool: "Runner", Class: class}}
}

func call(tool, inputJSON, extra string) string {
	return `{"hook_event_name":"PreToolUse","session_id":"s","tool_use_id":"tu-1","cwd":"/work/proj",` + extra + `"tool_name":"` + tool + `","tool_input":` + inputJSON + `}`
}

func TestClassifiedToolIsJudgedAsItsStandIn(t *testing.T) {
	tests := []struct {
		name, class, input string
		wantTool           string
		wantCommand        string
		wantPaths          []string
		wantURL            string
	}{
		{"cmd is judged like Bash", "cmd", `{"cmd":"git status","description":"x"}`, "Bash", "git status", nil, ""},
		{"command is judged like Bash", "cmd", `{"command":"ls"}`, "Bash", "ls", nil, ""},
		{"path is judged like a write", "path", `{"path":"/work/proj/a.txt"}`, "Write", "", []string{"/work/proj/a.txt"}, ""},
		{"url is judged like WebFetch", "url", `{"url":"https://example.com"}`, "WebFetch", "", nil, "https://example.com"},
		{"no input is a harmless host tool", "none", `{"all":true}`, "TodoWrite", "", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := classRig(t, runnerAs(tt.class))
			r.judge.d = policy.Decision{Verdict: policy.Ask, RuleID: "git.force-push"}
			out := r.ev.PreToolUse(context.Background(), input(t, call("Runner", tt.input, "")))
			if out.Verdict != "ask" || out.RuleID != "git.force-push" {
				t.Fatalf("the verdict of the stand-in rules was not kept: %+v", out)
			}
			if len(r.judge.calls) != 1 {
				t.Fatalf("judge calls = %d", len(r.judge.calls))
			}
			c := r.judge.calls[0]
			if c.Tool != tt.wantTool || c.Command != tt.wantCommand || c.URL != tt.wantURL || !slices.Equal(c.Paths, tt.wantPaths) {
				t.Errorf("judged %+v", c)
			}
			// The audit entry names the tool as it was called.
			if got := r.audit.entries[0]; got.Tool != "Runner" {
				t.Errorf("audit tool = %q", got.Tool)
			}
		})
	}
}

// A classification never allows by itself: an allow is only what the rules of
// the stand-in say.
func TestClassifiedToolFollowsTheVerdictOfTheStandIn(t *testing.T) {
	r := classRig(t, runnerAs("cmd"))
	r.judge.d = policy.Decision{Verdict: policy.Deny, RuleID: "git.destroy"}
	out := r.ev.PreToolUse(context.Background(), input(t, call("Runner", `{"cmd":"rm -rf /"}`, "")))
	if out.Verdict != "deny" {
		t.Errorf("verdict = %q", out.Verdict)
	}
}

func TestUnclassifiedAndUnfitCallsAsk(t *testing.T) {
	tests := []struct {
		name    string
		entries map[string]toolclass.Entry
		input   string
		extra   string
		taint   bool
		want    string // text of the reason, "" for the plain unknown tool reason
	}{
		{"not classified", nil, `{"cmd":"ls"}`, "", false, "does not know the tool Runner"},
		{"another class now", runnerAs("none"), `{"cmd":"ls"}`, "", false, "different kind of target"},
		{"command sent only sometimes", runnerAs("cmd"), `{}`, "", false, "different kind of target"},
		{"mixed shape", runnerAs("cmd"), `{"cmd":"ls","path":"/"}`, "", false, "more than one target"},
		{"empty command", runnerAs("cmd"), `{"cmd":""}`, "", false, "empty or not a string"},
		{"a field zaslon cannot judge", runnerAs("none"), `{"script":"x"}`, "", false, "cannot judge"},
		{"tainted session", runnerAs("cmd"), `{"cmd":"ls"}`, "", true, "untrusted content"},
		{"subagent", runnerAs("cmd"), `{"cmd":"ls"}`, `"agent_id":"a1","agent_type":"x",`, false, "subagent"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := classRig(t, tt.entries)
			r.taint.st = taint.State{Tainted: tt.taint}
			out := r.ev.PreToolUse(context.Background(), input(t, call("Runner", tt.input, tt.extra)))
			if out.Verdict != "ask" || out.RuleID != "zaslon.unknown-tool" {
				t.Fatalf("out = %+v", out)
			}
			if !strings.Contains(out.Reason, tt.want) {
				t.Errorf("reason = %q, want %q in it", out.Reason, tt.want)
			}
			if len(r.judge.calls) != 0 {
				t.Errorf("the engine judged a call it has no rule for")
			}
		})
	}
}

func TestUnknownToolAuditShape(t *testing.T) {
	tests := []struct {
		name, input, extra, want string
	}{
		{"a class", `{"cmd":"ls"}`, "", "Runner cmd"},
		{"no input", `{}`, "", "Runner none"},
		{"input that fits no class", `{"q":"x"}`, "", "Runner other"},
		{"a subagent is no evidence", `{"cmd":"ls"}`, `"agent_id":"a1","agent_type":"x",`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := classRig(t, nil)
			r.ev.PreToolUse(context.Background(), input(t, call("Runner", tt.input, tt.extra)))
			e := r.audit.entries[0]
			if e.Shape != tt.want || e.Rule != "zaslon.unknown-tool" {
				t.Errorf("entry = %+v", e)
			}
			if strings.Contains(e.Shape, "ls") && tt.want != "Runner cmd" {
				t.Errorf("the shape carries a value: %q", e.Shape)
			}
		})
	}
}

// An unreadable classification file keeps the ask, and says so.
func TestClassificationReadErrorKeepsTheAsk(t *testing.T) {
	r := classRig(t, runnerAs("cmd"))
	r.ev.d.ToolClasses.Source = fakeClasses{entries: runnerAs("cmd"), err: errors.New("corrupt")}
	out := r.ev.PreToolUse(context.Background(), input(t, call("Runner", `{"cmd":"ls"}`, "")))
	if out.RuleID != "zaslon.unknown-tool" || len(r.errs) == 0 {
		t.Errorf("out = %+v, errors = %v", out, r.errs)
	}
}

// Without the dependency nothing changes for a tool that is not listed.
func TestNoClassificationsWithoutTheDependency(t *testing.T) {
	r := newRig(t)
	out := r.ev.PreToolUse(context.Background(), input(t, call("Runner", `{"cmd":"ls"}`, "")))
	if out.RuleID != "zaslon.unknown-tool" || r.audit.entries[0].Shape != "" {
		t.Errorf("out = %+v, entry = %+v", out, r.audit.entries[0])
	}
}

// A listed tool is never reclassified, whatever the file says.
func TestListedToolsAreNotClassified(t *testing.T) {
	r := classRig(t, map[string]toolclass.Entry{"Bash": {Tool: "Bash", Class: "none"}})
	r.ev.PreToolUse(context.Background(), input(t, call("Bash", `{"command":"ls"}`, "")))
	if r.judge.calls[0].Tool != "Bash" || r.judge.calls[0].Command != "ls" {
		t.Errorf("judged %+v", r.judge.calls[0])
	}
}

// Every stand-in is a tool the guard lists, so a classification never lands on
// the ask of an unknown tool by itself.
func TestStandInsAreListedTools(t *testing.T) {
	cfg, err := toolclass.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	cat, err := loadToolCatalog(toolsYAML)
	if err != nil {
		t.Fatal(err)
	}
	for name, cl := range cfg.Classes {
		if !cat.known(cl.StandIn) {
			t.Errorf("class %s: stand-in %s is not in tools.yml", name, cl.StandIn)
		}
		if got := cfg.Classes[name].Target; got != "" {
			// The target field is what BuildCall reads for the stand-in.
			probe := standIn(input(t, call("Runner", `{}`, "")), cl, "v")
			if probe.ToolInput[got] != "v" {
				t.Errorf("class %s: target %s not set", name, got)
			}
		}
	}
	if Unlisted("Bash") || !Unlisted("Runner") {
		t.Error("Unlisted is wrong")
	}
}
