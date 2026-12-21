package app

import (
	"strconv"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/untrusted"
)

// Names of the hidden text signal in the taint state, the audit log and the
// redaction counts.
const (
	// sourceKindHidden is the taint source kind of a session that met hidden
	// or bidirectional characters.
	sourceKindHidden = "hidden-text"
	// countHidden is the count key of replaced characters. It is not a secret
	// rule, so the summaries of redacted secrets leave it out.
	countHidden = "hidden-text"
	// reasonHiddenOutput and reasonHiddenInput are the audit reasons.
	reasonHiddenOutput = "hidden-text-output"
	reasonHiddenInput  = "hidden-text-input"
)

// hiddenCount returns how many hidden or bidirectional characters the strings
// of v hold. Only the count leaves this function, never the text.
func hiddenCount(v any) int {
	switch t := v.(type) {
	case string:
		_, n := untrusted.Neutralise(t)
		return n
	case []any:
		total := 0
		for _, item := range t {
			total += hiddenCount(item)
		}
		return total
	case map[string]any:
		total := 0
		for _, item := range t {
			total += hiddenCount(item)
		}
		return total
	}
	return 0
}

// markHidden records that hidden text reached the session. It returns false
// when the mark could not be written, which the caller turns into a warning
// because losing it would lower the guard.
func (e *Evaluator) markHidden(in hook.Input) bool {
	src := taint.Source{Kind: sourceKindHidden, Ref: in.ToolName, Tier: taint.TierUntrusted}
	if err := e.d.Taint.Mark(in.SessionID, src, e.projectMark(in)...); err != nil {
		e.report(err)
		return false
	}
	return true
}

// hiddenInOutput handles the count of replaced characters of a tool output:
// it marks the session, records the finding and warns the agent. The count is
// taken out of counts so the redaction summaries only list secret rules.
func (e *Evaluator) hiddenInOutput(in hook.Input, counts map[string]int, res *PostResult) {
	n := counts[countHidden]
	delete(counts, countHidden)
	if n == 0 {
		return
	}
	ok := e.markHidden(in)
	e.record(audit.Entry{
		Event: "post", Session: in.SessionID, Tool: in.ToolName, Rule: sourceKindHidden,
		Reason: reasonHiddenOutput, InputSHA256: audit.HashInput(in.ToolResponse),
	})
	res.Warning = joinWarnings(res.Warning, e.d.Msg.Text("app.post.hidden_text", "tool", in.ToolName, "count", strconv.Itoa(n)))
	if !ok {
		res.Warning = joinWarnings(res.Warning, e.d.Msg.Text("app.post.taint_failed", "tool", in.ToolName))
	}
}

// hiddenInInput marks the session when the arguments of a call hold hidden or
// bidirectional characters, before the judge reads the trust state, so the
// stricter tier applies to this very call.
func (e *Evaluator) hiddenInInput(in hook.Input) {
	if hiddenCount(in.ToolInput) == 0 {
		return
	}
	e.markHidden(in)
	e.record(audit.Entry{
		Event: "pre", Session: in.SessionID, Tool: in.ToolName, Rule: sourceKindHidden,
		Reason: reasonHiddenInput, InputSHA256: inputHash(in),
	})
}
