package cli

import (
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// explainSessionDefault is the session id `zaslon explain` uses without --session.
const explainSessionDefault = "explain"

func explainSession(id string) string {
	if id == "" {
		return explainSessionDefault
	}
	return id
}

// explainProvenance prints which values of the call came from untrusted output
// of the named session and the verdict that follows. It reads the state of
// that session and never changes it.
func (c explainCmd) explainProvenance(res config.Resolved, call policy.Call, st taint.State, d policy.Decision) {
	ev, err := c.newEvaluator(res)
	if err != nil {
		c.printf(c.Err, "cli.hook.warning", "error", c.errText(err))
		return
	}
	in := hook.Input{HookEventName: hook.EventPreToolUse, ToolName: call.Tool, ToolInput: call.Input, SessionID: call.Session}
	next, hits := ev.ApplyProvenance(in, call, st, d)
	if len(hits) == 0 {
		return
	}
	c.printf(c.Out, "cli.explain.provenance", "text", ev.ProvenanceText(hits))
	c.printf(c.Out, "cli.explain.provenance_verdict", "verdict", string(next.Verdict), "rule", next.RuleID)
}
