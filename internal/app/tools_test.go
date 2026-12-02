package app

import (
	"context"
	"strings"
	"testing"
)

func TestKnownTools(t *testing.T) {
	c, err := loadToolCatalog(toolsYAML)
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]bool{
		"Bash": true, "Task": true, "Agent": true, "WebSearch": true, "NotebookEdit": true,
		"mcp__srv__tool": true, "mcp__": true,
		"TaskCreate": true, "TaskUpdate": true, "ToolSearch": true, "SlashCommand": true, "LSP": true, "SendMessage": true,
		"EnterWorktree": true, "ExitWorktree": true, "CronList": true, "KillBash": true,
		"REPL": false, "Monitor": false, "Workflow": false, "Artifact": false, "RemoteTrigger": false,
		"bash": false, "Teleport": false, "": false, "xmcp__a": false,
	}
	for name, want := range tests {
		if got := c.known(name); got != want {
			t.Errorf("known(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestLoadToolCatalogRejects(t *testing.T) {
	for name, doc := range map[string]string{
		"empty":   "known_tools: []\n",
		"unknown": "known_tools: [Bash]\nextra: 1\n",
		"broken":  "known_tools: [",
	} {
		if _, err := loadToolCatalog([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// An unknown tool is asked without the engine, an MCP tool still reaches it.
func TestPreToolUseUnknownTool(t *testing.T) {
	doc := func(tool string) string {
		return `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/w","tool_name":"` + tool + `","tool_input":{}}`
	}
	r := newRig(t)
	d := r.ev.PreToolUse(context.Background(), input(t, doc("Teleport")))
	if d.Verdict != "ask" || d.RuleID != ruleUnknownTool || !strings.Contains(d.Reason, "Teleport") {
		t.Errorf("decision = %+v", d)
	}
	if len(r.judge.calls) != 0 || len(r.audit.entries) != 1 || r.audit.entries[0].Rule != ruleUnknownTool {
		t.Errorf("judge %d audit %+v", len(r.judge.calls), r.audit.entries)
	}
	d = r.ev.PreToolUse(context.Background(), input(t, doc("mcp__srv__do")))
	if d.Verdict != "allow" || len(r.judge.calls) != 1 {
		t.Errorf("mcp decision = %+v, judge calls %d", d, len(r.judge.calls))
	}
}
