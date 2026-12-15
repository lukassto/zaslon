package app

import (
	"strings"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/mcp"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/slashpath"
	"github.com/lukassto/zaslon/internal/taint"
)

// Rule ids of the input checks of MCP tools. A hit of a path, shell, SQL or
// URL check keeps the rule id of the check that fired, so the answer says what
// was found and the same rule has one id wherever it fires.
const (
	ruleMCPInputTooLarge = "mcp.input-too-large"
	ruleMCPPathOutside   = "mcp.path-outside-project"
)

// mcpInputs judges the string fields of an MCP tool call as if the agent had
// made the call itself: a path field as a Read or Write, a command field as a
// Bash call, a SQL field as a `psql -c` call, a URL field as a WebFetch. The
// server default decides whether a tool may run at all, and these checks
// decide whether this input is something the built-in tools would be stopped
// from doing. The strictest answer wins and nothing here lifts a verdict.
// Free text is left to mcpSecrets, whose catalogue already reads
// credential assignments such as `NAME=value`, `NAME: value` and JSON pairs.
func (e *Evaluator) mcpInputs(m *MCP, in hook.Input, st taint.State, d policy.Decision) policy.Decision {
	if !strings.HasPrefix(in.ToolName, mcpToolPrefix) {
		return d
	}
	_, tool, _ := mcp.Split(in.ToolName)
	leaves, complete := m.Catalog.Leaves(tool, in.ToolInput)
	class := m.Catalog.Classify(tool)
	for _, l := range leaves {
		if d.Verdict == policy.Deny {
			return d
		}
		d = tighten(d, e.mcpLeaf(in, st, l, class))
	}
	if !complete {
		d = tighten(d, policy.Decision{
			Verdict: policy.Ask, RuleID: ruleMCPInputTooLarge,
			Reason: e.d.Msg.Text("app.mcp.input_too_large", "tool", in.ToolName),
		})
	}
	return d
}

// mcpLeaf judges one string of the input.
func (e *Evaluator) mcpLeaf(in hook.Input, st taint.State, l mcp.Leaf, class mcp.Class) policy.Decision {
	allow := policy.Decision{Verdict: policy.Allow}
	if l.Value == "" {
		return allow
	}
	synth, ok := syntheticInput(in, l, class)
	if !ok {
		return allow
	}
	call := BuildCall(synth, e.d.Call)
	r := e.judge(synth, call, st)
	if r.Verdict == policy.Allow && l.Kind == mcp.KindPath {
		r = e.mcpPathScope(in, l)
	}
	if r.Verdict == policy.Allow {
		return allow
	}
	r.Reason = e.d.Msg.Text("app.mcp.input_field", "tool", in.ToolName, "field", l.Field, "why", r.Reason)
	return r
}

// mcpPathScope asks about a path that leaves the project. The host asks
// before its own file tools touch a file outside the project, but it does not
// look at the input of an MCP tool, so a trusted file server could read or
// write any file the user can reach. A relative path counts from the working
// directory of the call, the way the host resolves its own tools; a server
// with a root of its own may resolve it elsewhere, which is one more reason to
// ask about any path whose `..` steps leave the project. The scratchpad of the
// session counts as inside.
func (e *Evaluator) mcpPathScope(in hook.Input, l mcp.Leaf) policy.Decision {
	abs, _ := slashpath.Resolve(l.Value, in.Cwd, e.d.Call.Home)
	project := e.d.Call.ProjectDir
	if project == "" {
		project = in.Cwd
	}
	for _, dir := range []string{project, in.Cwd, in.ScratchpadDir} {
		if slashpath.Inside(abs, dir) {
			return policy.Decision{Verdict: policy.Allow}
		}
	}
	return policy.Decision{
		Verdict: policy.Ask, RuleID: ruleMCPPathOutside,
		Reason: e.d.Msg.Text("app.mcp.path_outside", "path", l.Value),
	}
}

// syntheticInput maps a leaf to the input of the built-in tool it stands for.
// A tool that is not a read counts as a writer for its paths, because the name
// of a tool is a hint a server chooses itself.
func syntheticInput(in hook.Input, l mcp.Leaf, class mcp.Class) (hook.Input, bool) {
	out := in
	switch l.Kind {
	case mcp.KindPath:
		out.ToolName, out.ToolInput = toolWrite, map[string]any{"file_path": l.Value}
		if class == mcp.ClassRead {
			out.ToolName = toolRead
		}
	case mcp.KindCommand:
		out.ToolName, out.ToolInput = toolBash, map[string]any{"command": l.Value}
	case mcp.KindSQL:
		out.ToolName, out.ToolInput = toolBash, map[string]any{"command": "psql -c " + shellQuote(l.Value)}
	case mcp.KindURL:
		out.ToolName, out.ToolInput = toolWebFetch, map[string]any{"url": l.Value}
	case mcp.KindText:
		// Free text has no built-in tool to stand for. The secret catalogue
		// reads it, see mcpSecrets.
		return in, false
	}
	return out, true
}

// shellQuote single-quotes s for a POSIX shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
