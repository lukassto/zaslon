package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/cli"
)

// runNullStdin runs the command the way an approval client does: standard
// input is the null device. It runs in process, because the command asks the
// system for a proof of presence and a test must never show that prompt: the
// fake of TestMain answers it. The checks that look at the process itself
// (the null device, the parent) are set the way a client has them.
func (s sandbox) runNullStdin(t *testing.T, extra []string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	vars := map[string]string{}
	for _, kv := range append(s.env(), extra...) {
		k, v, _ := strings.Cut(kv, "=")
		vars[k] = v
	}
	t.Chdir(s.project)
	env, err := buildEnv("")
	if err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	env.Out, env.Err, env.In = &out, &errb, strings.NewReader("")
	env.Getenv = func(k string) string { return vars[k] }
	env.Platform.StdinKind = "null"
	env.ParentCommand = func() string { return "" }
	code = cli.Run(t.Context(), env, args)
	return out.String(), errb.String(), code
}

// seedRoutine writes a log in which the guard asked about cmdRule three times
// on three days and the person let it run, in the sandbox project.
func (s sandbox) seedRoutine(t *testing.T, rule, shape string) {
	t.Helper()
	cfg, err := audit.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	deps := audit.SystemDeps(cfg)
	var at time.Time
	deps.Clock = clockFn(func() time.Time { return at })
	if err := os.MkdirAll(s.stateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	l, err := audit.New(filepath.Join(s.stateDir(), "audit.jsonl"), cfg, deps)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		at = time.Now().UTC().AddDate(0, 0, -i)
		id := fmt.Sprintf("seed-%d", i)
		if err := l.Append(audit.Entry{Event: "pre", Session: "old", Verdict: "ask", Rule: rule, ToolUse: id, Project: s.project, Shape: shape}); err != nil {
			t.Fatal(err)
		}
		at = at.Add(time.Second)
		if err := l.Append(audit.Entry{Event: "post", Session: "old", ToolUse: id}); err != nil {
			t.Fatal(err)
		}
	}
}

type clockFn func() time.Time

func (f clockFn) Now() time.Time { return f() }

func (s sandbox) matchDoc(command, session string) string {
	return `{"tool_name":"Bash","tool_input":{"command":` + quote(command) + `},"cwd":` + quote(s.project) + `,"session_id":` + quote(session) + `}`
}

// TestLearnUIEndToEnd runs the whole client flow with the real binary and the
// built-in rules: suggest, match, apply without a terminal, and the use of
// the learned approval by the hook.
func TestLearnUIEndToEnd(t *testing.T) {
	s := newSandbox(t)
	pre := s.preUse(t, "probe", "probe-1", forceCmd) // "ask" and a first audit entry
	if pre != "ask" {
		t.Fatalf("the command is %q, the test needs an ask", pre)
	}
	rule := askingRuleOf(t, s, forceCmd)
	s.seedRoutine(t, rule, "Bash git reset --hard <arg>")

	out, stderr, code := s.run(t, "", "learn", "--suggest", "--format", "json")
	if code != 0 {
		t.Fatalf("suggest: %d %s", code, stderr)
	}
	var sug struct {
		Schema      int `json:"schema"`
		Suggestions []struct {
			ID, Rule string
			Runs     int
		} `json:"suggestions"`
	}
	if err := json.Unmarshal([]byte(out), &sug); err != nil || sug.Schema != 1 || len(sug.Suggestions) != 1 || sug.Suggestions[0].Runs != 3 {
		t.Fatalf("suggest = %s (%v)", out, err)
	}
	id := sug.Suggestions[0].ID

	start := time.Now()
	out, stderr, code = s.run(t, s.matchDoc(forceCmd, "ui-session"), "learn", "--match", "--format", "json")
	t.Logf("learn --match took %s (budget in data/learn.yaml)", time.Since(start))
	if code != 0 || !strings.Contains(out, `"id":"`+id+`"`) {
		t.Fatalf("match: %d %s %s", code, out, stderr)
	}
	if out, _, _ = s.run(t, s.matchDoc("ls -la", "ui-session"), "learn", "--match", "--format", "json"); out != `{"schema":1,"match":null}`+"\n" {
		t.Errorf("an unrelated call matched: %s", out)
	}

	// The refusals of the channel.
	if _, _, code := s.run(t, "", "learn", "--apply", id, "--ui-confirmed", "--format", "json"); code == 0 {
		t.Error("a pipe on stdin was accepted")
	}
	if out, _, code := s.runNullStdin(t, []string{"CLAUDECODE=1"}, "learn", "--apply", id, "--ui-confirmed", "--format", "json"); code == 0 || !strings.Contains(out, "refused_agent") {
		t.Errorf("an agent session applied: %d %s", code, out)
	}
	if list, _, _ := s.run(t, "", "allow", "list"); !strings.Contains(list, "no active approvals") {
		t.Fatalf("a refused apply left an approval: %s", list)
	}

	out, stderr, code = s.runNullStdin(t, nil, "learn", "--apply", id, "--ui-confirmed", "--format", "json")
	if code != 0 || !strings.Contains(out, `"kind":"learned"`) {
		t.Fatalf("apply: %d %s %s", code, out, stderr)
	}
	if got := s.preUse(t, "clean", "tu-learned", "git reset --hard HEAD~7"); got != "" {
		t.Errorf("the learned approval did not lower the ask: %q", got)
	}
	s.postWebFetch(t, "tainted")
	if got, _ := s.verdict(t, "tainted", forceCmd); got == "" {
		t.Error("a tainted session was approved by a learned approval")
	}
	logData, err := os.ReadFile(filepath.Join(s.stateDir(), "audit.jsonl"))
	if err != nil || !strings.Contains(string(logData), `"confirmed_by":"ui"`) {
		t.Errorf("no audit entry with confirmed_by: %v", err)
	}
	if list, _, _ := s.run(t, "", "allow", "list"); !strings.Contains(list, "(learned)") {
		t.Errorf("allow list: %s", list)
	}
}

// askingRuleOf returns the rule id that asks about command, from explain.
func askingRuleOf(t *testing.T, s sandbox, command string) string {
	t.Helper()
	out, _, code := s.run(t, "", "explain", command)
	if code != 0 {
		t.Fatalf("explain: %d", code)
	}
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(line, "verdict: ask by "); ok {
			return strings.TrimSpace(rest)
		}
	}
	t.Fatalf("no asking rule in:\n%s", out)
	return ""
}
