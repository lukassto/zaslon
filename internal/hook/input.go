package hook

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// MaxInputBytes caps the hook input. Tool responses can be large, but a hook
// that buffers without a limit is a memory bomb for a guard that must stay
// fast, so anything above the cap is treated as a failure (and answered with
// ask).
const MaxInputBytes = 8 << 20

// Hook event names as Claude Code sends them in hook_event_name.
const (
	EventPreToolUse  = "PreToolUse"
	EventPostToolUse = "PostToolUse"
	// EventUserPromptSubmit carries the text the user typed in the "prompt" field.
	EventUserPromptSubmit = "UserPromptSubmit"
)

// Input is the JSON document Claude Code writes to the stdin of a command
// hook. Only fields that Zaslon uses are typed. Everything else is kept
// verbatim in Extra, so a newer host never breaks parsing and the evaluator
// can still look at it, but the adapter itself ignores it.
type Input struct {
	HookEventName  string `json:"hook_event_name"`
	SessionID      string `json:"session_id"`
	TranscriptPath string `json:"transcript_path"`
	// ScratchpadDir is the scratchpad directory of the session. Hosts before
	// Claude Code 2.1.257 do not send it, and it is also absent for a session
	// without a scratchpad.
	ScratchpadDir  string `json:"scratchpad_dir"`
	Cwd            string `json:"cwd"`
	PermissionMode string `json:"permission_mode"`
	ToolName       string `json:"tool_name"`
	ToolUseID      string `json:"tool_use_id"`
	AgentID        string `json:"agent_id"`
	AgentType      string `json:"agent_type"`

	// ToolInput holds the tool arguments. Numbers are json.Number so that a
	// round trip through updatedInput never changes them.
	ToolInput map[string]any `json:"tool_input"`

	// ToolResponse is the raw tool result of PostToolUse. Its shape depends on
	// the tool (an object for most, a string for a failed call).
	ToolResponse json.RawMessage `json:"tool_response"`

	// DurationMS is the optional tool run time of PostToolUse.
	DurationMS *float64 `json:"duration_ms"`

	// Extra holds all fields that are not typed above, such as prompt_id
	// or effort.
	Extra map[string]json.RawMessage `json:"-"`
}

// ErrInputTooLarge is returned when stdin exceeds MaxInputBytes.
var ErrInputTooLarge = errors.New("hook input exceeds the size limit")

// ParseInput reads one hook input document from r. It is strict: the input
// must be a single JSON object without trailing data, no larger than
// MaxInputBytes, with a hook_event_name. Fields of the wrong type are an
// error rather than ignored, because a guard that silently drops a field it
// expected would evaluate something other than what the host will run.
func ParseInput(r io.Reader) (Input, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxInputBytes+1))
	if err != nil {
		return Input{}, failf("input.read", err)
	}
	if len(data) > MaxInputBytes {
		return Input{}, ErrInputTooLarge
	}
	return ParseInputBytes(data)
}

// failf builds an error from the text catalogue. It loads the catalogue only
// on this error path, the success path never pays for it.
func failf(id string, cause error, kv ...string) error {
	c := MustDefaults()
	return c.errorf(id, cause, kv...)
}

// ParseInputBytes is ParseInput for data already in memory.
func ParseInputBytes(data []byte) (Input, error) {
	if len(data) > MaxInputBytes {
		return Input{}, ErrInputTooLarge
	}
	raw, err := decodeObjectMembers(data)
	if err != nil {
		return Input{}, err
	}
	var in Input
	setters := in.setters()
	for key, val := range raw {
		set, known := setters[key]
		if !known {
			if in.Extra == nil {
				in.Extra = make(map[string]json.RawMessage)
			}
			in.Extra[key] = val
			continue
		}
		if err := set(val); err != nil {
			return Input{}, failf("input.field", err, "field", key)
		}
	}
	if in.HookEventName == "" {
		return Input{}, failf("input.no_event", nil)
	}
	return in, nil
}

// decodeObjectMembers checks that data is exactly one JSON object and returns
// its raw members.
func decodeObjectMembers(data []byte) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var raw map[string]json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, failf("input.empty", nil)
		}
		return nil, failf("input.not_object", err)
	}
	if raw == nil {
		return nil, failf("input.null", nil)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, failf("input.trailing", nil)
	}
	return raw, nil
}

// setters maps each typed field to the function that decodes it.
func (in *Input) setters() map[string]func(json.RawMessage) error {
	str := func(dst *string) func(json.RawMessage) error {
		return func(v json.RawMessage) error { return decodeString(v, dst) }
	}
	return map[string]func(json.RawMessage) error{
		"hook_event_name": str(&in.HookEventName),
		"session_id":      str(&in.SessionID),
		"transcript_path": str(&in.TranscriptPath),
		"scratchpad_dir":  str(&in.ScratchpadDir),
		"cwd":             str(&in.Cwd),
		"permission_mode": str(&in.PermissionMode),
		"tool_name":       str(&in.ToolName),
		"tool_use_id":     str(&in.ToolUseID),
		"agent_id":        str(&in.AgentID),
		"agent_type":      str(&in.AgentType),
		"tool_input":      func(v json.RawMessage) error { return decodeObject(v, &in.ToolInput) },
		"tool_response":   func(v json.RawMessage) error { in.ToolResponse = v; return nil },
		"duration_ms":     func(v json.RawMessage) error { return decodeNullable(v, &in.DurationMS) },
	}
}

// decodeString decodes a JSON string, treating null as the empty string.
func decodeString(val json.RawMessage, dst *string) error {
	if bytes.Equal(val, []byte("null")) {
		return nil
	}
	return wrapJSON(json.Unmarshal(val, dst))
}

// decodeNullable decodes any value that json handles, null leaves dst nil.
func decodeNullable[T any](val json.RawMessage, dst **T) error {
	if bytes.Equal(val, []byte("null")) {
		return nil
	}
	return wrapJSON(json.Unmarshal(val, dst))
}

// decodeObject decodes a JSON object with numbers kept as json.Number.
func decodeObject(val json.RawMessage, dst *map[string]any) error {
	if bytes.Equal(val, []byte("null")) {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(val))
	dec.UseNumber()
	return wrapJSON(dec.Decode(dst))
}

// wrapJSON marks a decoding error. The caller adds the field name, so the
// error text stays the decoder's own.
func wrapJSON(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("decode: %w", err)
}
