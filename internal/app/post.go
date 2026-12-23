package app

import (
	"context"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/taint"
)

// Audit reason codes of PostToolUse entries. They are codes, not prose.
const (
	reasonRedacted    = "redacted"
	reasonUnsupported = "redaction-unsupported"
	reasonTainted     = "tainted"
	reasonRan         = "ran"
)

// PostResult is the outcome of PostToolUse. Changed and Warning can both be
// set when a decoy value was removed from the output.
type PostResult struct {
	// Replacement is the new tool output, valid when Changed is true.
	Replacement any
	Changed     bool
	// Warning is text for the agent and the human, set when secrets were found
	// in an output the host would not accept a replacement for.
	Warning string
}

// PostToolUse implements [hook.Evaluator]. The warning of [Evaluator.Post] is
// not part of that interface, the CLI adds it, see Post.
func (e *Evaluator) PostToolUse(ctx context.Context, in hook.Input) (any, bool) {
	r := e.Post(ctx, in)
	return r.Replacement, r.Changed
}

// Post marks untrusted content in the session and removes secrets from the
// tool output. A failure to record taint is turned into a warning, because
// losing the mark would silently lower the guard for the rest of the session.
func (e *Evaluator) Post(ctx context.Context, in hook.Input) PostResult {
	var res PostResult
	if in.ToolUseID != "" {
		// A tool that ran has a post entry. Together with a "pre" ask of the
		// same id it tells `zaslon learn` that a person let the call run.
		// Only what learn needs: the session and the tool use id. Every tool
		// call writes one of these, so no further field is kept.
		e.recordLean(audit.Entry{Event: "post", Session: in.SessionID, Reason: reasonRan, ToolUse: in.ToolUseID})
	}
	e.learnMCP(in)
	if src, ok := e.taintSource(in); ok {
		src = e.resultTier(in, src)
		if err := e.d.Taint.Mark(in.SessionID, src, e.projectMark(in)...); err != nil {
			e.report(err)
			res.Warning = e.d.Msg.Text("app.post.taint_failed", "tool", in.ToolName)
		} else {
			e.record(audit.Entry{Event: "post", Session: in.SessionID, Tool: in.ToolName, Reason: reasonTainted, InputSHA256: audit.HashInput(in.ToolResponse)})
			res.Warning = joinWarnings(res.Warning, e.recordProvenance(in))
		}
	}
	e.recordOwnWritten(in)
	var found []span
	replacement, counts, out := e.redact(in, &res, &found)
	e.remember(in, found, &res)
	e.hiddenInOutput(in, counts, &res)
	switch out {
	case outReplaced:
		res.Replacement, res.Changed = replacement, true
		if len(counts) > 0 {
			e.recordRedaction(in, reasonRedacted, counts)
			e.noticeRedaction(ctx, in, counts)
		}
	case outUnsupported:
		if len(counts) == 0 {
			break // Only hidden text was found: the warning above is the whole answer.
		}
		res.Warning = joinWarnings(res.Warning, e.d.Msg.Text("app.post.redaction_unsupported", "tool", in.ToolName, "rules", summarize(counts)))
		e.recordRedaction(in, reasonUnsupported, counts)
		e.noticeRedaction(ctx, in, counts)
	case outNone:
	}
	return res
}

func joinWarnings(a, b string) string {
	if a == "" {
		return b
	}
	return a + " " + b
}

func (e *Evaluator) recordRedaction(in hook.Input, reason string, counts map[string]int) {
	e.record(audit.Entry{
		Event: "post", Session: in.SessionID, Tool: in.ToolName,
		Reason: reason, Rule: summarize(counts), InputSHA256: audit.HashInput(in.ToolResponse),
	})
}

// taintSource decides whether the output of the call brought content in that
// the user did not write.
func (e *Evaluator) taintSource(in hook.Input) (taint.Source, bool) {
	if in.ToolName == toolWebFetch && e.d.TrustedHosts.ContainsURL(str(in.ToolInput, "url")) {
		if pat, ok := taint.TrustedURLUse(str(in.ToolInput, "url"), e.d.TrustedHosts); ok {
			e.noteTrustedUse([]string{pat})
		}
		return taint.Source{}, false
	}
	if src, ok := taint.ClassifyTool(in.ToolName); ok {
		return src, true
	}
	if e.tools.shell(in.ToolName) {
		return e.bashSource(str(in.ToolInput, "command"))
	}
	if in.ToolName == toolRead {
		return e.readSource(in)
	}
	return taint.Source{}, false
}

func (e *Evaluator) readSource(in hook.Input) (taint.Source, bool) {
	call := BuildCall(in, e.d.Call)
	if len(call.Paths) == 0 {
		return taint.Source{}, false
	}
	src, ok := taint.ClassifyRead(call.Paths[0], call.ProjectDir)
	if ok && src.Tier <= taint.TierSemi && e.readsOwnWrittenFile(in.SessionID, call.Paths[0]) {
		return taint.Source{}, false
	}
	return src, ok
}
