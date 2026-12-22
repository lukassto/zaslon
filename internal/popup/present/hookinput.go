package present

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// EventName is the only hook event the popup answers.
const EventName = "PermissionRequest"

// ErrInput is returned for a payload that is not a usable PermissionRequest.
var ErrInput = errors.New("invalid hook input")

// MCPServer is the server of an MCP tool call.
type MCPServer struct {
	Name string `json:"name"`
}

// HookInput is the PermissionRequest payload. Unknown fields are ignored.
type HookInput struct {
	EventName string `json:"hook_event_name"`
	SessionID string `json:"session_id"`
	ToolUseID string `json:"tool_use_id"`
	Cwd       string `json:"cwd"`
	// TranscriptPath is the session transcript; only its project folder name is used.
	TranscriptPath string          `json:"transcript_path"`
	ToolName       string          `json:"tool_name"`
	AgentID        any             `json:"agent_id"`
	ToolInput      map[string]any  `json:"-"`
	RawInput       json.RawMessage `json:"tool_input"`
	MCPServer      *MCPServer      `json:"mcp_server"`
}

// IsSubagent says whether the host set an agent_id: a subagent made the request.
func (h HookInput) IsSubagent() bool {
	if s, ok := h.AgentID.(string); ok {
		return s != ""
	}
	return h.AgentID != nil
}

// ParseHookInput reads and validates the payload.
func ParseHookInput(raw []byte) (HookInput, error) {
	var h HookInput
	if err := json.Unmarshal(raw, &h); err != nil {
		return HookInput{}, fmt.Errorf("%w: %w", ErrInput, err)
	}
	if h.EventName != EventName || h.ToolName == "" {
		return HookInput{}, fmt.Errorf("%w: unexpected event or no tool name", ErrInput)
	}
	h.ToolInput = map[string]any{}
	if len(bytes.TrimSpace(h.RawInput)) > 0 {
		if err := json.Unmarshal(h.RawInput, &h.ToolInput); err != nil || h.ToolInput == nil {
			return HookInput{}, fmt.Errorf("%w: tool_input is not an object", ErrInput)
		}
	}
	return h, nil
}

// IndentJSON renders a JSON document with two-space indent, keys in input
// order and non-ASCII characters as they are, like the reference's json.dumps.
func IndentJSON(raw json.RawMessage) string {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var b strings.Builder
	if writeValue(&b, dec, 0) != nil {
		return string(raw)
	}
	return b.String()
}

func writeValue(b *strings.Builder, dec *json.Decoder, depth int) error {
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("token: %w", err)
	}
	switch v := tok.(type) {
	case json.Delim:
		return writeContainer(b, dec, v, depth)
	case string:
		b.WriteString(quote(v))
	case json.Number:
		b.WriteString(v.String())
	case bool:
		b.WriteString(strconv.FormatBool(v))
	default:
		b.WriteString("null")
	}
	return nil
}

func writeContainer(b *strings.Builder, dec *json.Decoder, open json.Delim, depth int) error {
	closer, isObj := "]", open == '{'
	if isObj {
		closer = "}"
	}
	b.WriteString(string(open))
	pad := strings.Repeat("  ", depth+1)
	first := true
	for dec.More() {
		b.WriteString(map[bool]string{true: "\n", false: ",\n"}[first])
		first = false
		b.WriteString(pad)
		if isObj {
			key, err := dec.Token()
			if err != nil {
				return fmt.Errorf("key: %w", err)
			}
			ks, _ := key.(string)
			b.WriteString(quote(ks) + ": ")
		}
		if err := writeValue(b, dec, depth+1); err != nil {
			return err
		}
	}
	if _, err := dec.Token(); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	if !first {
		b.WriteString("\n" + strings.Repeat("  ", depth))
	}
	b.WriteString(closer)
	return nil
}

// escapes are the short JSON escapes Python's json.dumps uses.
var escapes = map[rune]string{'"': `\"`, '\\': `\\`, '\n': `\n`, '\r': `\r`, '\t': `\t`, '\b': `\b`, '\f': `\f`} //nolint:gochecknoglobals // read-only table

// quote escapes a string like Python's json.dumps with ensure_ascii off.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch esc, short := escapes[r]; {
		case short:
			b.WriteString(esc)
		case r < 0x20:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
