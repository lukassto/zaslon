package replay

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
)

// ClaudeFormat is the transcript format of Claude Code: one JSON object per
// line, tool calls as tool_use blocks of assistant messages and results as
// tool_result blocks of user messages.
func ClaudeFormat(c Config) Format {
	return Format{
		Name:  "claude",
		Root:  c.Roots["claude"],
		Match: func(string) bool { return true }, // the fallback of auto detection
		New:   func() Parser { return claudeParser{} },
	}
}

type claudeParser struct{}

type claudeLine struct {
	SessionID string `json:"sessionId"`
	Cwd       string `json:"cwd"`
	Timestamp string `json:"timestamp"`
	Message   struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type claudeBlock struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
}

const (
	markUse    = `"tool_use"`
	markResult = `"tool_result"`
)

// Decode skips every line without a tool block before parsing it, because
// most of a transcript is prose and a full parse of it is wasted work.
func (claudeParser) Decode(line []byte) []Event {
	if !bytes.Contains(line, []byte(markUse)) && !bytes.Contains(line, []byte(markResult)) {
		return nil
	}
	var l claudeLine
	if json.Unmarshal(line, &l) != nil {
		return nil
	}
	var blocks []claudeBlock
	if json.Unmarshal(l.Message.Content, &blocks) != nil {
		return nil // a plain string is a prompt, not a tool block
	}
	at, _ := time.Parse(time.RFC3339Nano, l.Timestamp)
	var out []Event
	for _, b := range blocks {
		switch b.Type {
		case "tool_use":
			out = append(out, Event{Kind: EventCall, ID: b.ID, Session: l.SessionID, Tool: b.Name, Cwd: l.Cwd, Input: decodeObject(b.Input), At: at})
		case "tool_result":
			out = append(out, Event{Kind: EventResult, ID: b.ToolUseID, Session: l.SessionID, Output: resultText(b.Content), At: at})
		}
	}
	return out
}

// decodeObject parses a JSON object, keeping numbers as json.Number like the hook does.
func decodeObject(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	m := map[string]any{}
	if dec.Decode(&m) != nil {
		return map[string]any{}
	}
	return m
}

// resultText flattens a tool result, which is a string or a list of text blocks.
func resultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
		b.WriteByte('\n')
	}
	return b.String()
}
