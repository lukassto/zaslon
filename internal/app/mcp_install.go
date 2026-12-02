package app

import (
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/mcp"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/shell"
)

// findingReason is the text for what the install checks saw.
func (e *Evaluator) findingReason(code, tool string) string {
	switch code {
	case mcp.CodeInstall:
		return e.d.Msg.Text("app.mcp.finding.install", "tool", tool)
	case mcp.CodeConfigEdit:
		return e.d.Msg.Text("app.mcp.finding.config_edit", "tool", tool)
	case mcp.CodeTempDir:
		return e.d.Msg.Text("app.mcp.finding.temp_dir", "tool", tool)
	case mcp.CodeInsecureURL:
		return e.d.Msg.Text("app.mcp.finding.insecure_url", "tool", tool)
	case mcp.CodeRawIP:
		return e.d.Msg.Text("app.mcp.finding.raw_ip", "tool", tool)
	}
	return e.d.Msg.Text("app.mcp.finding.non_registry", "tool", tool)
}

// mcpInstall flags the commands and file edits that install or configure an
// MCP server, and the package runners that fetch from an untrusted source.
func (e *Evaluator) mcpInstall(m *MCP, in hook.Input, call policy.Call, d policy.Decision) policy.Decision {
	var f mcp.Finding
	switch {
	case in.ToolName == toolBash || in.ToolName == toolPowerShell:
		f = e.inspectCommand(m.Catalog, call.Command)
	case containsStr(m.Catalog.Install.Writers, in.ToolName) && len(call.Paths) > 0:
		f = m.Catalog.InspectConfigEdit(call.Paths[0], editText(m.Catalog, in.ToolInput))
	}
	if !f.Found() {
		return d
	}
	if m.Policy == nil {
		f.Verdict, f.Rule = mcp.Stricter(f.Verdict, mcp.Ask), ruleMCPConfigInvalid
	}
	return tighten(d, policy.Decision{
		Verdict: toPolicyVerdict(f.Verdict), RuleID: f.Rule,
		Reason: e.findingReason(f.Code, in.ToolName),
	})
}

// inspectCommand analyses a command line, but only when its text can contain
// an install or a launcher. A line that cannot be read is left to the engine.
func (e *Evaluator) inspectCommand(cat *mcp.Catalog, line string) mcp.Finding {
	if line == "" || !cat.MightInstall(line) {
		return mcp.Finding{}
	}
	a, err := e.sh.get()
	if err != nil {
		return mcp.Finding{}
	}
	return cat.InspectCommands(invocations(a.Analyze(line)))
}

func invocations(an shell.Analysis) []mcp.Invocation {
	out := make([]mcp.Invocation, 0, len(an.Commands))
	for _, c := range an.Commands {
		if c.Name != "" {
			out = append(out, mcp.Invocation{Name: c.Name, Args: c.Args})
		}
	}
	return out
}

// editText joins the new text of a Write, Edit or MultiEdit call.
func editText(cat *mcp.Catalog, input map[string]any) string {
	parts := textFields(cat, input)
	if list, ok := input[cat.Install.EditListField].([]any); ok {
		for _, item := range list {
			if m, ok := item.(map[string]any); ok {
				parts = append(parts, textFields(cat, m)...)
			}
		}
	}
	return joinLines(parts)
}

// textFields returns the new text fields of one input object.
func textFields(cat *mcp.Catalog, m map[string]any) []string {
	var parts []string
	for _, f := range cat.Install.TextFields {
		if s, ok := m[f].(string); ok {
			parts = append(parts, s)
		}
	}
	return parts
}

func joinLines(parts []string) string {
	n := 0
	for _, p := range parts {
		n += len(p) + 1
	}
	b := make([]byte, 0, n)
	for _, p := range parts {
		b = append(append(b, p...), '\n')
	}
	return string(b)
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
