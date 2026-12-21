package app

import (
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// Names the canary effects use in the taint state and the audit log.
const (
	// sourceKindCanary is the taint source kind of a session that read a decoy.
	sourceKindCanary = "canary"
	// countCanary is the redaction count of decoy values.
	countCanary = "canary.value"
	// ruleCanaryOutput is the audit rule of a decoy value found in a tool output.
	ruleCanaryOutput = "canary.output"
	// reasonCanaryOutput is the audit reason code of the same event.
	reasonCanaryOutput = "decoy-in-output"
	// eventCanary is the audit event of a decoy hit in a call.
	eventCanary = "canary"
	// rulePrefixCanary starts the id of every canary policy rule.
	rulePrefixCanary = "canary."
)

// redact removes secrets and decoy values from the tool output. A decoy value
// in an output means the decoy was read, so the session is marked and a
// warning is added, whether or not the host accepts a replacement.
func (e *Evaluator) redact(in hook.Input, res *PostResult, spans *[]span) (any, map[string]int, outcome) {
	plain := func(s string, counts map[string]int) string { return redactCollecting(s, counts, spans) }
	if e.d.Canary == nil {
		return redactResponseWith(e.tools, in.ToolName, in.ToolResponse, plain)
	}
	var refs []string
	red := func(s string, counts map[string]int) string {
		out, found := e.d.Canary.redactString(s)
		if len(found) > 0 {
			counts[countCanary]++
			refs = append(refs, found...)
		}
		return redactCollecting(out, counts, spans)
	}
	replacement, counts, out := redactResponseWith(e.tools, in.ToolName, in.ToolResponse, red)
	if len(refs) > 0 {
		slices.Sort(refs)
		e.canaryFound(in, slices.Compact(refs), res)
	}
	return replacement, counts, out
}

// canaryFound marks the session, records the finding and warns. A failure to
// mark is a warning too, because losing the mark would lower the guard.
func (e *Evaluator) canaryFound(in hook.Input, refs []string, res *PostResult) {
	failed := false
	for _, ref := range refs {
		src := taint.Source{Kind: sourceKindCanary, Ref: ref, Tier: taint.TierUntrusted}
		if err := e.d.Taint.Mark(in.SessionID, src, e.projectMark(in)...); err != nil {
			e.report(err)
			failed = true
		}
	}
	e.record(audit.Entry{
		Event: "post", Session: in.SessionID, Tool: in.ToolName,
		Rule: ruleCanaryOutput, Reason: reasonCanaryOutput,
		InputSHA256: audit.HashInput(in.ToolResponse), Preview: e.d.Canary.describe(refs),
	})
	res.Warning = joinWarnings(res.Warning, e.d.Msg.Text("app.post.canary_found", "tool", in.ToolName, "refs", strings.Join(refs, ", ")))
	if failed {
		res.Warning = joinWarnings(res.Warning, e.d.Msg.Text("app.post.taint_failed", "tool", in.ToolName))
	}
}

// recordCanaryPre writes the audit entry of a call that a canary rule decided.
// The policy names the decoys by reference, the registry adds id and path.
func (e *Evaluator) recordCanaryPre(in hook.Input, d policy.Decision) {
	if e.d.Canary == nil || len(d.Refs) == 0 || !strings.HasPrefix(d.RuleID, rulePrefixCanary) {
		return
	}
	e.record(audit.Entry{
		Event: eventCanary, Session: in.SessionID, Tool: in.ToolName,
		Verdict: string(d.Verdict), Rule: d.RuleID, Reason: strings.TrimPrefix(d.RuleID, rulePrefixCanary),
		InputSHA256: inputHash(in), Preview: e.d.Canary.describe(d.Refs),
	})
}
