package app

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/shell"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/toolclass"
)

// Deps are the collaborators of an [Evaluator]. Judge, Taint and Msg are
// required. Audit, Notify and OnError may be nil.
type Deps struct {
	Judge Judge
	Taint TaintStore
	// Provenance follows values from untrusted output. Nil means off.
	Provenance Provenance
	Audit      AuditSink
	Notify     Notifier
	Msg        messages.Messages
	// OnError receives failures that must not change the verdict, such as an
	// audit log that cannot be written. The CLI prints them to stderr.
	OnError func(error)
	// Call carries the home and project directory for BuildCall.
	Call CallContext
	// Version is recorded in every audit entry.
	Version string
	// Canary is the decoy registry of this call. Nil means no decoys.
	Canary *Canary
	// Fingerprints records the secrets a session reads and denies outbound
	// calls that carry one. Nil means no fingerprints.
	Fingerprints *Fingerprints
	// DeniedPaths remembers the paths a denied call touched and asks before a
	// file tool changes one of them. Nil means off.
	DeniedPaths *DeniedPaths
	// OwnWritten lets a read of a file outside the project that this session
	// wrote and that is unchanged pass without the semi taint. Nil means off.
	OwnWritten *OwnWritten
	// TaintRelease records the calls that taint held back and lets the owner
	// release one of them once. Nil means off.
	TaintRelease *TaintRelease
	// Monitor selects verdicts that are observed only. The zero value enforces.
	Monitor Monitor
	// Approvals lowers an ask to an allow for a call a person approved. Nil
	// means no approvals.
	Approvals *Approvals
	// CommandGrants lowers an ask about a shell command for a command grant of
	// the owner. Nil means none, which is what the default setting gives.
	CommandGrants *CommandGrants
	// Redirect rewrites a risky command into its reversible form. The zero
	// value is off.
	Redirect Redirect
	// Blast adds a line of numbers to the reason of an ask or deny. Nil means
	// no measurement.
	Blast *Blast
	// AskRepeat adds a note to the reason of an ask that the same rule has
	// raised often in the session. Nil means off.
	AskRepeat *AskRepeat
	// MCP is the MCP and agent tool hygiene. Nil means off.
	MCP *MCP
	// ToolClasses judges a tool that tools.yml does not list by the class a
	// person gave it. Nil means no classification, every such tool asks.
	ToolClasses *ToolClasses
	// Wrappers is the user's table of extra command wrappers, see
	// [shell.Options]. Nil means none.
	Wrappers []byte
	// TrustedHosts are the person's own servers: a fetch from them does not
	// taint the session. The zero value trusts nothing.
	TrustedHosts taint.HostSet
	// TrustedUse records that fetches passed untainted because of these
	// trusted patterns. Nil means no record. It must not block or return an
	// error: the verdict does not depend on it.
	TrustedUse func(patterns []string)
}

// Evaluator implements [hook.Evaluator] on top of a [Judge].
type Evaluator struct {
	d     Deps
	sh    *analyzer
	tools toolCatalog
}

// New checks the dependencies and returns the evaluator.
func New(d Deps) (*Evaluator, error) {
	if d.Judge == nil || d.Taint == nil || d.Msg == nil {
		return nil, errors.New("app: Judge, Taint and Msg are required")
	}
	tools, err := loadToolCatalog(toolsYAML)
	if err != nil {
		return nil, err
	}
	d.Call.tools = &tools
	return &Evaluator{d: d, sh: &analyzer{wrappers: d.Wrappers}, tools: tools}, nil
}

var _ hook.Evaluator = (*Evaluator)(nil)

// PreToolUse maps the input to a call, asks the judge and records the result.
// A taint state that cannot be read arrives as a tainted state, which only
// makes the judge stricter, so the read error needs no handling beyond a report.
func (e *Evaluator) PreToolUse(ctx context.Context, in hook.Input) hook.Decision {
	orig := in
	e.hiddenInInput(in)
	st, err := e.d.Taint.Get(in.SessionID)
	e.report(err)
	e.recordDecay(in.SessionID, st)
	// A classified tool is judged as its stand-in from here on, so every check
	// below sees the command, path or URL the stand-in rules read. The audit
	// entry keeps the tool as called.
	in, unk := e.classify(in, BuildCall(in, e.d.Call), st)
	call := BuildCall(in, e.d.Call)
	d := e.judge(in, call, st)
	polRule, polTrigger := d.RuleID, d.Trigger
	if d.RuleID == ruleUnknownTool {
		d.Reason = e.unknownReason(in, unk)
	}
	d = e.mcpGuard(in, call, st, d)
	d, appr := e.applyApproval(call, d, st)
	d, cgrant := e.applyCommandGrant(call, d, st, appr.ID != "")
	d, hits := e.ApplyProvenance(in, call, st, d)
	// A path that a denied call touched asks, whatever an approval or release said.
	d = e.deniedPathGuard(in.ToolName, in.SessionID, call, d)
	// The session-secret check runs last: it denies whatever the policy, approvals and provenance said.
	d = e.egressGuard(in, call, d)
	// The owner may have released this one call of a tainted session. It runs
	// after every other check and lowers only what taint held back.
	d, rel := e.taintRelease(in, orig, call, d)
	out := hook.Decision{
		Verdict:     string(d.Verdict),
		RuleID:      d.RuleID,
		Reason:      d.Reason,
		Intent:      d.Intent,
		Alternative: d.Alternative,
		Message:     d.Message, FixSuggestion: d.FixSuggestion,
		Trigger: e.trigger(d, polRule, polTrigger, hits),
	}
	if heldByTaint(d) {
		out.Lift = e.liftText(in.SessionID, releaseLift(rel))
	}
	blastKind := d.Blast
	reason := provenanceReason(hits)
	if reason == "" && appr.Release != "" {
		reason = approval.ReleaseReason(appr.Release)
	}
	if reason == "" && cgrant.ID != "" {
		reason = grantUsed + cgrant.ID
	}
	observed := e.d.Monitor.Observes(d)
	if !observed {
		e.recordDenied(in.SessionID, call, d)
		if out.Lift != "" {
			e.blocked(in.SessionID)
		}
	}
	entry := audit.Entry{
		Event: "pre", Session: in.SessionID, Tool: orig.ToolName,
		Verdict: out.Verdict, Rule: out.RuleID, InputSHA256: inputHash(orig), Monitored: observed,
		Reason: reason, Preview: provenanceNote(hits),
		ToolUse: in.ToolUseID, Project: call.ProjectDir, Shape: appr.Shape, Tainted: st.Tainted, Approval: appr.ID,
	}
	annotateRelease(&entry, rel)
	if d.RuleID == ruleUnknownTool {
		// The ask of an unlisted tool is evidence for a classification, see
		// internal/learn. The shape holds the tool and its class word only.
		entry.Shape = unk.Shape
	}
	if rd, ok := e.redirect(in, call, d, gate{st: st, approved: appr.ID != "" || cgrant.ID != "", hits: len(hits), observed: observed}); ok {
		out = e.redirectDecision(out, rd)
		entry.Verdict, entry.Shape, entry.Rewrite = out.Verdict, rd.original, rd.rewritten
	}
	if out.Verdict == hook.VerdictAsk && !observed {
		out.Reason = e.repeatReason(in.SessionID, out.RuleID, out.Reason)
	}
	e.record(entry)
	e.recordCanaryPre(in, d)
	if observed {
		// The audit entry above keeps the verdict that would have applied. The
		// answer carries nothing else, so the user and the agent see no trace.
		return hook.Decision{Verdict: hook.VerdictAllow, NoOpinion: true}
	}
	if blastKind != "" && (out.Verdict == hook.VerdictAsk || out.Verdict == hook.VerdictDeny) {
		out.Blast = e.blastLine(ctx, blastKind, call)
	}
	if e.d.Notify != nil && (out.Verdict == hook.VerdictAsk || out.Verdict == hook.VerdictDeny) {
		e.d.Notify.Notify(ctx, out)
	}
	return out
}

// blastLine measures what the call would touch. A call that cannot be
// analysed has no line.
func (e *Evaluator) blastLine(ctx context.Context, kind string, call policy.Call) string {
	if e.d.Blast == nil {
		return ""
	}
	var an shell.Analysis
	if call.Command != "" {
		a, err := e.sh.get()
		if err != nil {
			return ""
		}
		an = a.Analyze(call.Command)
	}
	return e.d.Blast.Line(ctx, kind, call, an)
}

// ruleUnknownTool is the rule id of the answer for a tool that is not in
// tools.yml.
const ruleUnknownTool = toolclass.RuleUnknownTool

// ruleNoCommand is the rule id of the answer for a shell tool call whose input
// has no usable command, such as a Monitor call that watches a WebSocket.
const ruleNoCommand = "zaslon.no-command"

// judge asks the policy engine, except for a tool the guard does not know:
// the engine has no rule for its input, so the only safe answer is ask.
func (e *Evaluator) judge(in hook.Input, call policy.Call, st taint.State) policy.Decision {
	if e.tools.shell(in.ToolName) {
		if _, ok := commandOf(in.ToolInput); !ok {
			return policy.Decision{
				Verdict: policy.Ask, RuleID: ruleNoCommand,
				Reason: e.d.Msg.Text("app.no_command", "tool", in.ToolName),
			}
		}
	}
	if e.tools.known(in.ToolName) {
		return e.d.Judge.Evaluate(call, st)
	}
	return policy.Decision{
		Verdict: policy.Ask, RuleID: ruleUnknownTool,
		Reason: e.d.Msg.Text("app.unknown_tool", "tool", in.ToolName),
	}
}

// record appends an audit entry. A failure is reported, never fatal: the
// decision is already made, and refusing to answer would only unguard the call.
func (e *Evaluator) record(entry audit.Entry) {
	if e.d.Audit == nil {
		return
	}
	entry.ZaslonVersion = e.d.Version
	e.report(e.d.Audit.Append(entry))
}

// recordLean is record without the version field, for entries that every
// tool call writes and that only need to exist.
func (e *Evaluator) recordLean(entry audit.Entry) {
	if e.d.Audit == nil {
		return
	}
	e.report(e.d.Audit.Append(entry))
}

func (e *Evaluator) report(err error) {
	if err != nil && e.d.OnError != nil {
		e.d.OnError(err)
	}
}

// inputHash is the SHA-256 of what the call asked for: the command for shell
// tools, the canonical JSON of the tool input otherwise. Only the hash is kept.
func inputHash(in hook.Input) string {
	if cmd, ok := in.ToolInput["command"].(string); ok {
		return audit.HashInput([]byte(cmd))
	}
	data, err := json.Marshal(in.ToolInput)
	if err != nil {
		return audit.HashInput(nil)
	}
	return audit.HashInput(data)
}

// FailClosed returns an evaluator for a process that could not set itself up
// (broken configuration, no policy engine). It asks for every call with the
// given reason and keeps every tool result as it is.
func FailClosed(ruleID, reason string) hook.Evaluator {
	return failClosed{rule: ruleID, reason: reason}
}

type failClosed struct{ rule, reason string }

func (f failClosed) PreToolUse(context.Context, hook.Input) hook.Decision {
	return hook.Decision{Verdict: hook.VerdictAsk, RuleID: f.rule, Reason: f.reason}
}

func (failClosed) PostToolUse(context.Context, hook.Input) (any, bool) { return nil, false }
