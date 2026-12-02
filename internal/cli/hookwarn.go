package cli

import (
	"encoding/json"

	"github.com/lukassto/zaslon/internal/hook"
)

// withWarning adds a warning to an answer that already replaces the tool
// output, for the agent as context and for the human as a message. An answer
// that cannot be decoded is returned unchanged: the replacement matters more
// than the warning, and a replaced decoy value carries its own marker.
func withWarning(answer []byte, warn string) []byte {
	var r hook.Response
	if err := json.Unmarshal(answer, &r); err != nil || r.HookSpecificOutput == nil {
		return answer
	}
	r.HookSpecificOutput.AdditionalContext = warn
	r.SystemMessage = warn
	out, err := r.Marshal()
	if err != nil {
		return answer
	}
	return out
}
