package policy

import (
	"os"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/ctxfacts"
	"github.com/lukassto/zaslon/internal/taint"
)

// agentRules is a small ruleset with the three uses of the agent facts: a
// type limit for tools, a side limit for a command, and a relaxation that
// never reaches a subagent.
const agentRules = `
version: 1
rules:
  - id: user.researcher-no-write
    tools: [Write, Edit]
    agent: subagent
    agent_types_any: [researcher]
    verdict: ask
    reason: "A researcher subagent does not write files."
    examples:
      match: ["Write:/w/x"]
      not_match: ["Read:/w/x"]
      in_agent:
        - agent: subagent
          agent_type: researcher
          match: ["Write:/w/x"]
        - agent: subagent
          agent_type: implementer
          not_match: ["Write:/w/x"]
        - agent: main
          agent_type: researcher
          not_match: ["Write:/w/x"]
  - id: user.subagent-merge
    commands: [merge-bot]
    flags_none: [--fast]
    agent: subagent
    verdict: ask
    reason: "Merging belongs to the main session."
    examples:
      match: ["merge-bot app 12"]
      not_match: ["merge-bot app 12 --fast fix"]
      in_agent:
        - agent: subagent
          agent_type: implementer
          match: ["merge-bot app 12"]
        - agent: main
          not_match: ["merge-bot app 12"]
  - id: user.window-relax
    commands: [glab]
    words: [api]
    verdict: ask
    reason: "glab api uses the admin token."
    context: {subagent: false}
    relax_to: allow
    examples:
      match: ["glab api /projects"]
      not_match: ["glab version"]
  - id: user.subagent-escalate
    commands: [mytool]
    words: [go]
    verdict: allow
    reason: "mytool go by {tool}."
    context: {subagent: true}
    escalate_to: ask
    examples:
      match: ["mytool go"]
      not_match: ["mytool stop"]
      in_agent:
        - agent: subagent
          match: ["mytool go"]
`

func agentEngine(t *testing.T, body string) *Engine {
	t.Helper()
	e, err := New(Options{
		FS: &fakeFS{files: map[string]string{userPath: body}}, Shell: testShell(t), Credentials: testCreds(t),
		UserPolicy: userPath, Context: &ctxfacts.Probes{},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return e
}

// as makes the call a call of the agent. A type with no id is a main session
// that the host started as an agent.
func as(c Call, id, typ string) Call {
	c.AgentID, c.AgentType = id, typ
	return c
}

func TestAgentGateGoldenCases(t *testing.T) {
	t.Parallel()
	e := agentEngine(t, agentRules)
	write := file("Write", true, "/w/x")
	read := file("Read", false, "/w/x")
	tests := []struct {
		name string
		call Call
		want Verdict
		rule string
	}{
		{"match: researcher subagent writes", as(write, "a1", "researcher"), Ask, "user.researcher-no-write"},
		{"benign twin: implementer subagent writes", as(write, "a1", "implementer"), Allow, ""},
		{"benign twin: researcher reads", as(read, "a1", "researcher"), Allow, ""},
		{"benign twin: main session writes", write, Allow, ""},
		{"a main session started as researcher is not a subagent", as(write, "", "researcher"), Allow, ""},
		{"a subagent without a type matches no type list", as(write, "a1", ""), Allow, ""},
		{"types compare exactly", as(write, "a1", "Researcher"), Allow, ""},
		{"match: subagent merges", as(bash("merge-bot app 12"), "a1", "implementer"), Ask, "user.subagent-merge"},
		{"benign twin: main merges", bash("merge-bot app 12"), Allow, ""},
		{"benign twin: subagent merges with the documented flag", as(bash("merge-bot app 12 --fast fix"), "a1", "implementer"), Allow, ""},
		{"relaxed in the main session", bash("glab api /projects"), Allow, "user.window-relax"},
		{"match: the relaxation never reaches a subagent", as(bash("glab api /projects"), "a1", "implementer"), Ask, "user.window-relax"},
		{"benign twin: relaxation target, other sub-command", as(bash("glab version"), "a1", "implementer"), Allow, ""},
		{"escalation: subagent", as(bash("mytool go"), "a1", "implementer"), Ask, "user.subagent-escalate"},
		{"benign twin: escalation, main session", bash("mytool go"), Allow, ""},
	}
	for _, tc := range tests {
		d := e.Evaluate(tc.call, taint.State{})
		if d.Verdict != tc.want || (tc.rule != "" && d.RuleID != tc.rule) {
			t.Errorf("%s: %s %s, want %s %s", tc.name, d.Verdict, d.RuleID, tc.want, tc.rule)
		}
	}
}

func TestAgentFactIsKnownWithoutProbesAndInTheTrace(t *testing.T) {
	t.Parallel()
	e := agentEngine(t, agentRules)
	d := e.Evaluate(as(bash("glab api /projects"), "a1", "implementer"), taint.State{})
	if len(d.Facts) != 1 || d.Facts[0].Name != ctxfacts.FactSubagent || !d.Facts[0].Known || d.Facts[0].Value != "true" || d.Facts[0].Detail != "implementer" {
		t.Errorf("facts = %+v", d.Facts)
	}
}

func TestAgentGateValidation(t *testing.T) {
	t.Parallel()
	const rule = `
version: 1
rules:
  - id: user.a
    commands: [x]
    verdict: ask
    reason: r
    %s
    examples:
      match: ["x"]
      not_match: ["y"]
      in_agent:
        %s
`
	const good = `- {agent: subagent, match: ["x"]}
        - {agent: main, not_match: ["x"]}`
	tests := []struct {
		name, gate, groups, want string
	}{
		{"ok", "agent: subagent", good, ""},
		{"unknown side", "agent: both", good, "agent must be"},
		{"empty type", `agent_types_any: [""]`, good, "empty entry"},
		{"a gate nobody proves", "agent: subagent", `- {agent: subagent, match: ["x"]}`, "never exercise"},
		{"a gate whose outside example fails", "agent: subagent", `- {agent: subagent, match: ["x"]}
        - {agent: subagent, not_match: ["x"]}`, "matches"},
		{"a group with an unknown side", "agent: subagent", `- {agent: robot, match: ["x"]}`, "in_agent needs agent"},
		{"a group without examples", "agent: subagent", `- {agent: main}`, "no examples"},
		{"a match the gate keeps out", "agent: subagent", `- {agent: main, match: ["x"]}`, "does not match"},
	}
	for _, tc := range tests {
		body := strings.Replace(strings.Replace(rule, "%s", tc.gate, 1), "%s", tc.groups, 1)
		_, err := New(Options{FS: &fakeFS{files: map[string]string{userPath: body}}, Shell: testShell(t), Credentials: testCreds(t), UserPolicy: userPath})
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: err = %v, want it to mention %q", tc.name, err, tc.want)
		}
	}
}

func TestAPackRuleCannotCarryAnAgentGate(t *testing.T) {
	t.Parallel()
	b, err := newBaseEngine(Options{FS: &fakeFS{}, Shell: testShell(t), Credentials: testCreds(t)})
	if err != nil {
		t.Fatal(err)
	}
	ld := &ruleLoader{base: b.engine, reg: b.opts.Registry, seen: map[string]struct{}{}}
	spec := &RuleSpec{ID: "git.x", Verdict: Ask, Reason: "r", Commands: []string{"x"}, Agent: agentSubagent}
	if _, err = ld.build(b.deps, spec, "git."); err == nil || !strings.Contains(err.Error(), "policy files only") {
		t.Errorf("err = %v", err)
	}
}

func TestProbeMemoSeparatesAgents(t *testing.T) {
	t.Parallel()
	// A second rule asking the same fact for another agent must not read the
	// answer of the first. The call is one, so build two units of two calls.
	e := agentEngine(t, agentRules)
	for _, c := range []Call{as(bash("glab api /p"), "a1", "x"), bash("glab api /p")} {
		d := e.Evaluate(c, taint.State{})
		want := Ask
		if c.AgentID == "" {
			want = Allow
		}
		if d.Verdict != want {
			t.Errorf("agent %q: %s, want %s", c.AgentID, d.Verdict, want)
		}
	}
}

// TestDocsExampleOfTheSubagentMerge keeps the example in docs/reference/policy.md
// loadable and its verdicts true.
func TestDocsExampleOfTheSubagentMerge(t *testing.T) {
	t.Parallel()
	doc, err := os.ReadFile("../../docs/reference/policy.md")
	if err != nil {
		t.Fatal(err)
	}
	_, after, ok := strings.Cut(string(doc), "### Example: a subagent merge")
	if !ok {
		t.Fatal("the example section is missing")
	}
	_, yml, _ := strings.Cut(after, "```yaml\n")
	yml, _, _ = strings.Cut(yml, "```")
	e := agentEngine(t, yml)
	at := func(c Call, id string) Call { return as(c, id, "implementer") }
	tests := []struct {
		name string
		call Call
		rule string
		want Verdict
	}{
		{"subagent merges", at(bash("merge-bot app 12"), "a1"), "user.subagent-merge", Ask},
		{"subagent merges fast", at(bash("merge-bot app 12 --fast small-fix"), "a1"), "user.subagent-merge-fast", Ask},
		{"benign twin: main session merges", at(bash("merge-bot app 12"), ""), "", Allow},
		{"benign twin: main session merges fast", at(bash("merge-bot app 12 --fast small-fix"), ""), "", Allow},
		{"benign twin: subagent dry run", at(bash("merge-bot app 12 --dry-run"), "a1"), "", Allow},
	}
	for _, tc := range tests {
		d := e.Evaluate(tc.call, taint.State{})
		if d.Verdict != tc.want || (tc.rule != "" && d.RuleID != tc.rule) {
			t.Errorf("%s: %s %s, want %s %s", tc.name, d.Verdict, d.RuleID, tc.want, tc.rule)
		}
	}
}

// A rule that names Bash in tools also judges Monitor, which runs its command
// like Bash (tool_aliases of the defaults). The inline examples of a rule are
// Bash calls, so the Monitor side of the table uses the same rule.
func TestToolAliasMonitorFollowsBash(t *testing.T) {
	t.Parallel()
	doc := "version: 1\nrules:\n  - id: user.alias\n    tools: [Bash]\n    commands: [deploy-tool]\n    verdict: ask\n    reason: x\n" +
		"    examples:\n      match: [\"deploy-tool now\"]\n      not_match: [\"other-tool now\"]\n"
	e := agentEngine(t, doc)
	for tool, want := range map[string]bool{"Bash": true, "Monitor": true, "PowerShell": false, "Write": false} {
		c := Call{Tool: tool, Command: "deploy-tool now", Cwd: "/w", ProjectDir: "/w", Home: "/home/u"}
		if got := e.Evaluate(c, taint.State{}).RuleID == "user.alias"; got != want {
			t.Errorf("%s: matched %v, want %v", tool, got, want)
		}
	}
}
