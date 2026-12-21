package app

import (
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/fingerprint"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// egressGuard overrides the verdict of an outbound call that carries a value
// the session has read. The answer for a hit is deny whatever the policy said,
// the session is marked untrusted and the audit entry names the fingerprint,
// never the value. The message does not say which secret it was. When the
// stored fingerprints cannot be read an allow becomes an ask, because the call
// cannot be checked.
func (e *Evaluator) egressGuard(in hook.Input, call policy.Call, d policy.Decision) policy.Decision {
	f := e.d.Fingerprints
	if f == nil || d.Verdict == policy.Deny || !f.outbound(in, call.Paths, call.ProjectDir) {
		return d
	}
	ids, err := f.check(in)
	if err != nil {
		e.report(err)
		if d.Verdict != policy.Allow {
			return d
		}
		return policy.Decision{
			Verdict: policy.Ask, RuleID: ruleFingerprintUnavailable,
			Reason: e.d.Msg.Text("app.fingerprint.unavailable", "tool", in.ToolName),
		}
	}
	if len(ids) == 0 {
		return d
	}
	e.markSessionSecret(in, ids)
	return policy.Decision{
		Verdict: policy.Deny, RuleID: ruleSessionSecretEgress,
		Reason:        e.d.Msg.Text("app.fingerprint.denied", "tool", in.ToolName),
		Message:       e.d.Msg.Text("app.fingerprint.denied_message"),
		FixSuggestion: e.d.Msg.Text("app.fingerprint.denied_fix"),
	}
}

// markSessionSecret taints the session and writes the audit entry of a hit.
func (e *Evaluator) markSessionSecret(in hook.Input, ids []string) {
	for _, id := range ids[:min(len(ids), maxAuditIDs)] {
		e.report(e.d.Taint.Mark(in.SessionID, taint.Source{Kind: sourceKindSessionSecret, Ref: id, Tier: taint.TierUntrusted}, e.projectMark(in)...))
	}
	e.record(audit.Entry{
		Event: eventFingerprint, Session: in.SessionID, Tool: in.ToolName,
		Verdict: string(policy.Deny), Rule: ruleSessionSecretEgress, Reason: reasonEgress,
		InputSHA256: inputHash(in), Preview: previewIDs(ids),
	})
}

// check searches the strings of the tool input, and their decoded forms, for
// the fingerprints of the session. No stored set means no hit.
func (f *Fingerprints) check(in hook.Input) ([]string, error) {
	data, err := f.files.ReadSidecar(in.SessionID, f.cfg.FileSuffix)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, nil
	}
	set, err := fingerprint.Unmarshal(data, f.cfg)
	if err != nil {
		return nil, err
	}
	var texts []string
	collectStrings(in.ToolInput, &texts)
	return fingerprint.NewMatcher(set, f.cfg, f.dec).Check(texts...), nil
}
