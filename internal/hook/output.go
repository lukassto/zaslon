package hook

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

// Response is the JSON document a command hook writes to stdout on exit 0.
// Fields that are empty are omitted, so the JSON contains exactly what was
// set. Field order is fixed by the struct and so is stable for golden files.
type Response struct {
	HookSpecificOutput *SpecificOutput `json:"hookSpecificOutput,omitempty"`
	// SystemMessage is a warning shown to the human, not to the agent.
	SystemMessage string `json:"systemMessage,omitempty"`
}

// SpecificOutput is the hookSpecificOutput object. HookEventName is required
// by the host. The permission fields belong to PreToolUse, UpdatedToolOutput
// to PostToolUse, AdditionalContext to both.
type SpecificOutput struct {
	HookEventName            string         `json:"hookEventName"`
	PermissionDecision       string         `json:"permissionDecision,omitempty"`
	PermissionDecisionReason string         `json:"permissionDecisionReason,omitempty"`
	UpdatedInput             map[string]any `json:"updatedInput,omitempty"`
	AdditionalContext        string         `json:"additionalContext,omitempty"`
	UpdatedToolOutput        any            `json:"updatedToolOutput,omitempty"`
}

// PreToolUseResponse builds the PreToolUse answer for a verdict. The reason
// is shown to the human on ask and to the agent on deny. For allow the host
// only writes it to its debug log. An unknown verdict is an error, never a
// silent allow.
func PreToolUseResponse(verdict, reason string) (Response, error) {
	switch verdict {
	case VerdictAllow, VerdictAsk, VerdictDeny:
	default:
		return Response{}, failf("verdict.unknown", nil, "verdict", strconv.Quote(Sanitize(verdict, 40)))
	}
	return Response{HookSpecificOutput: &SpecificOutput{
		HookEventName:            EventPreToolUse,
		PermissionDecision:       verdict,
		PermissionDecisionReason: reason,
	}}, nil
}

// PreToolUseRewrite builds the PreToolUse answer that runs a rewritten tool
// input. The verdict is "ask" (the host shows the new input to the person),
// "allow" (it runs) or empty (the host's own flow decides, on the new input).
// A host that does not know updatedInput ignores it, so the answer then
// falls back to what the verdict alone means. The notice is for the human.
func PreToolUseRewrite(verdict, reason, notice string, updated map[string]any) (Response, error) {
	switch verdict {
	case "", VerdictAsk, VerdictAllow:
	default:
		return Response{}, failf("verdict.unknown", nil, "verdict", strconv.Quote(Sanitize(verdict, 40)))
	}
	return Response{
		HookSpecificOutput: &SpecificOutput{
			HookEventName:            EventPreToolUse,
			PermissionDecision:       verdict,
			PermissionDecisionReason: reason,
			UpdatedInput:             updated,
		},
		SystemMessage: notice,
	}, nil
}

// PostToolUseReplacement builds the PostToolUse answer that replaces the tool
// output. The host ignores a replacement that does not match the output shape
// of a built-in tool, and the tool has already run, so this only changes what
// the agent sees.
func PostToolUseReplacement(replacement any) Response {
	return Response{HookSpecificOutput: &SpecificOutput{
		HookEventName:     EventPostToolUse,
		UpdatedToolOutput: replacement,
	}}
}

// PostToolUseWarning builds the PostToolUse answer for a failure. It keeps
// the tool result (a PostToolUse hook cannot block, and dropping the result
// would hide it from the agent) and adds a warning for the agent and the
// human.
func PostToolUseWarning(text string) Response {
	return Response{
		HookSpecificOutput: &SpecificOutput{
			HookEventName:     EventPostToolUse,
			AdditionalContext: text,
		},
		SystemMessage: text,
	}
}

// Marshal encodes a Response as one line of JSON with a trailing newline.
// HTML escaping is off so reasons stay readable in logs and golden files.
func (r Response) Marshal() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(r); err != nil {
		return nil, fmt.Errorf("encoding hook response: %w", err)
	}
	return buf.Bytes(), nil
}
