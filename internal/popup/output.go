package popup

import (
	"encoding/json"

	"github.com/lukassto/zaslon/internal/popup/window"
)

// Behavior is how a hook run ends for Claude Code.
type Behavior string

// The three ways: allow, deny, or nothing (the normal prompt).
const (
	Allow    Behavior = "allow"
	Deny     Behavior = "deny"
	Fallback Behavior = "fallback"
)

// Outcome is the decision plus how the popup ended, for last-run.json.
type Outcome struct {
	Behavior  Behavior
	Message   string
	Result    *window.Result
	ElapsedMS int
	Meta      RunMeta
}

// RunMeta says which request a run was, without any request text: hashes of the
// call and the session, the tool name, whether a subagent asked and the
// window position.
type RunMeta struct {
	Call, Session, Tool string
	Subagent            bool
	Slot                *int
}

type decision struct {
	Behavior string `json:"behavior"`
	Message  string `json:"message,omitempty"`
}

type hookOutput struct {
	Specific struct {
		EventName string   `json:"hookEventName"`
		Decision  decision `json:"decision"`
	} `json:"hookSpecificOutput"`
}

// Render returns the JSON for allow and deny and "" for the fallback, which
// prints nothing: "ask the person normally".
func Render(o Outcome) string {
	if o.Behavior == Fallback {
		return ""
	}
	var out hookOutput
	out.Specific.EventName = "PermissionRequest"
	out.Specific.Decision = decision{Behavior: string(o.Behavior)}
	if o.Behavior == Deny {
		out.Specific.Decision.Message = o.Message
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return ""
	}
	return string(raw)
}
