package replay

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// CodexFormat is the rollout format of the Codex CLI: one JSON object per
// line with a timestamp, a type and a payload. The shapes follow the
// ResponseItem and RolloutItem definitions in codex-rs/protocol (checked
// 2026-12-02): function_call carries arguments as a JSON string, a
// local_shell_call has an exec action with command and working_directory,
// outputs are a string or a list of content items, and MCP tools are named
// mcp__server__tool. Calls are function_call, local_shell_call
// and custom_tool_call items, results are the matching *_output items. The
// older layout without the payload envelope is read too.
func CodexFormat(c Config) Format {
	return Format{
		Name:  "codex",
		Root:  c.Roots["codex"],
		Match: func(base string) bool { return strings.HasPrefix(base, c.CodexFilePrefix) },
		New:   func() Parser { return &codexParser{cfg: c.Codex} },
	}
}

type codexParser struct {
	cfg     CodexConfig
	session string
	cwd     string
}

type codexLine struct {
	Timestamp string          `json:"timestamp"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

type codexItem struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	Cwd       string          `json:"cwd"`
	Name      string          `json:"name"`
	Namespace string          `json:"namespace"`
	Arguments json.RawMessage `json:"arguments"`
	Input     json.RawMessage `json:"input"`
	CallID    string          `json:"call_id"`
	Output    json.RawMessage `json:"output"`
	Action    struct {
		Type    string   `json:"type"`
		Command []string `json:"command"`
		Cwd     string   `json:"working_directory"`
		Query   string   `json:"query"`
	} `json:"action"`
}

func (p *codexParser) Decode(line []byte) []Event {
	var l codexLine
	if json.Unmarshal(line, &l) != nil {
		return nil
	}
	payload := l.Payload
	if len(payload) == 0 {
		payload = bytes.Clone(line) // the older layout has no envelope
	}
	var it codexItem
	if json.Unmarshal(payload, &it) != nil {
		return nil
	}
	if isContext(l.Type) || isContext(it.Type) {
		p.remember(it)
		return nil
	}
	at, _ := time.Parse(time.RFC3339Nano, l.Timestamp)
	switch it.Type {
	case "function_call", "custom_tool_call":
		return p.call(it, at)
	case "local_shell_call":
		cmd := shellJoin(it.Action.Command, p.cfg)
		return p.one(it.CallID, "Bash", p.cwdOr(it.Action.Cwd), map[string]any{"command": cmd}, at)
	case "web_search_call":
		return p.one(it.CallID, p.cfg.SearchTool, p.cwd, map[string]any{"query": it.Action.Query}, at)
	case "function_call_output", "custom_tool_call_output", "local_shell_call_output":
		return []Event{{Kind: EventResult, ID: it.CallID, Session: p.session, Output: codexOutput(it.Output), At: at}}
	}
	return nil
}

func isContext(t string) bool { return t == "session_meta" || t == "turn_context" }

func (p *codexParser) remember(it codexItem) {
	if it.ID != "" {
		p.session = it.ID
	}
	if it.Cwd != "" {
		p.cwd = it.Cwd
	}
}

func (p *codexParser) cwdOr(c string) string {
	if c != "" {
		return c
	}
	return p.cwd
}

func (p *codexParser) one(id, tool, cwd string, in map[string]any, at time.Time) []Event {
	return []Event{{Kind: EventCall, ID: id, Session: p.session, Tool: tool, Cwd: cwd, Input: in, At: at}}
}

// call maps a function or custom tool call to the Claude Code tool it
// corresponds to, so the policy rules apply unchanged.
func (p *codexParser) call(it codexItem, at time.Time) []Event {
	args := p.arguments(it)
	cwd := p.cwdOr(firstString(args, p.cfg.CwdFields))
	switch {
	case slices.Contains(p.cfg.ShellTools, it.Name):
		return p.one(it.CallID, "Bash", cwd, map[string]any{"command": p.command(args)}, at)
	case slices.Contains(p.cfg.PatchTools, it.Name):
		return p.patch(it.CallID, cwd, firstString(args, p.cfg.PatchInputFields), at)
	case slices.Contains(p.cfg.SearchTools, it.Name):
		return p.one(it.CallID, p.cfg.SearchTool, cwd, args, at)
	}
	name := it.Name
	// Current Codex writes the qualified name mcp__server__tool, sometimes a
	// bare tool name next to a namespace mcp__server.
	if p.cfg.MCPPrefix != "" && strings.HasPrefix(it.Namespace, p.cfg.MCPPrefix) && !strings.HasPrefix(name, p.cfg.MCPPrefix) {
		name = it.Namespace + "__" + name
	} else if p.cfg.MCPPrefix != "" && strings.Contains(name, "__") && !strings.HasPrefix(name, p.cfg.MCPPrefix) {
		name = p.cfg.MCPPrefix + name
	}
	return p.one(it.CallID, name, cwd, args, at)
}

// arguments reads the argument object. Codex stores it as a JSON string for a
// function call and as a raw string for a custom tool.
func (p *codexParser) arguments(it codexItem) map[string]any {
	raw := it.Arguments
	if len(raw) == 0 {
		raw = it.Input
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if obj := decodeObject(json.RawMessage(s)); len(obj) > 0 {
			return obj
		}
		return map[string]any{p.cfg.PatchInputFields[0]: s}
	}
	return decodeObject(raw)
}

func (p *codexParser) command(args map[string]any) string {
	for _, f := range p.cfg.CommandFields {
		switch v := args[f].(type) {
		case string:
			return v
		case []any:
			parts := make([]string, 0, len(v))
			for _, e := range v {
				if s, ok := e.(string); ok {
					parts = append(parts, s)
				}
			}
			return shellJoin(parts, p.cfg)
		}
	}
	return ""
}

// patch makes one write call per file the patch names. A patch that names no
// file stays one call under the patch tool name, which the policy asks about.
func (p *codexParser) patch(id, cwd, text string, at time.Time) []Event {
	var out []Event
	for _, ln := range strings.Split(text, "\n") {
		for _, m := range p.cfg.PatchFileMarkers {
			if path, ok := strings.CutPrefix(ln, m); ok {
				callID := ""
				if len(out) == 0 {
					callID = id
				}
				out = append(out, p.one(callID, p.cfg.PatchTool, cwd, map[string]any{"file_path": strings.TrimSpace(path), "new_string": text}, at)...)
			}
		}
	}
	if len(out) == 0 {
		return p.one(id, p.cfg.PatchTools[0], cwd, map[string]any{"input": text}, at)
	}
	return out
}

func firstString(m map[string]any, fields []string) string {
	for _, f := range fields {
		if s, ok := m[f].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// shellJoin renders an argv as one command line. The common bash -lc "script"
// wrapper is unwrapped, because the script is what the policy must read.
func shellJoin(argv []string, c CodexConfig) string {
	if len(argv) >= 3 && slices.Contains(c.ShellWrappers, baseName(argv[0])) && slices.Contains(c.ShellWrapperFlags, argv[1]) {
		return argv[len(argv)-1]
	}
	parts := make([]string, len(argv))
	for i, a := range argv {
		parts[i] = quoteWord(a)
	}
	return strings.Join(parts, " ")
}

func baseName(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}

func quoteWord(a string) string {
	if a != "" && !strings.ContainsAny(a, " \t\n'\"\\$`;&|<>(){}*?[]#~!") {
		return a
	}
	return "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
}

// codexOutput returns the text of an output, which is a string, often a JSON
// document holding an "output" field, or a list of content items.
func codexOutput(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		var wrapped struct {
			Output string `json:"output"`
		}
		if json.Unmarshal([]byte(s), &wrapped) == nil && wrapped.Output != "" {
			return wrapped.Output
		}
		return s
	}
	return resultText(raw)
}
