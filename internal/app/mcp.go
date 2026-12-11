package app

import (
	"sort"
	"strings"
	"sync"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/mcp"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/secrets"
	"github.com/lukassto/zaslon/internal/taint"
)

// Rule ids of the MCP and agent tool checks that do not come from internal/mcp.
const (
	ruleMCPConfigInvalid  = "mcp.config-invalid"
	ruleMCPPinNew         = "mcp.pin-new"
	ruleMCPPinChanged     = "mcp.pin-changed"
	ruleMCPPinUnavailable = "mcp.pin-unavailable"
	ruleAgentToolEgress   = "secrets.agent-tool-egress"
	mcpToolPrefix         = "mcp__"
)

// MCP is the MCP hygiene of one hook process. Policy is nil when the policy
// files could not be loaded, and Err then says why: every MCP tool asks, and
// so does every install, until the file is fixed. Pins may be nil, which
// switches the pinning of tools off.
type MCP struct {
	Policy *mcp.Policy
	Err    error
	Pins   *mcp.PinStore
	// Catalog is the embedded data, needed even when Policy is nil.
	Catalog *mcp.Catalog
	// Trust is the trust a person gave to servers. Nil means no server is
	// trusted, unless OpenTrust provides it.
	Trust *Trust
	// OpenTrust builds Trust on the first MCP call that needs it. The hook
	// runs for every tool, so reading the key and the host files is left to
	// the calls that can use them.
	OpenTrust func() (*Trust, error)

	trustOnce sync.Once
	trustErr  error
}

// trust returns the trust of this process, opening it on first use.
func (m *MCP) trust() (*Trust, error) {
	m.trustOnce.Do(func() {
		if m.Trust == nil && m.OpenTrust != nil {
			m.Trust, m.trustErr = m.OpenTrust()
		}
	})
	return m.Trust, m.trustErr
}

// mcpGuard applies the MCP and agent tool checks on top of the verdict of the
// policy engine. Every check can only make the verdict stricter, so a trusted
// server never lifts an ask or a deny of the engine.
func (e *Evaluator) mcpGuard(in hook.Input, call policy.Call, st taint.State, d policy.Decision) policy.Decision {
	m := e.d.MCP
	if m == nil || m.Catalog == nil {
		return d
	}
	d = e.mcpTool(m, in, call, d)
	d = e.mcpSecrets(m, in, d)
	d = e.mcpInputs(m, in, st, d)
	return e.mcpInstall(m, in, call, d)
}

// tighten returns cand when it is stricter than d.
func tighten(d, cand policy.Decision) policy.Decision {
	if verdictRank(cand.Verdict) > verdictRank(d.Verdict) {
		return cand
	}
	return d
}

func verdictRank(v policy.Verdict) int {
	switch v {
	case policy.Deny:
		return 3
	case policy.Ask:
		return 2
	case policy.Allow:
		return 1
	}
	return 0
}

func toPolicyVerdict(v mcp.Verdict) policy.Verdict {
	switch v {
	case mcp.Deny:
		return policy.Deny
	case mcp.Allow:
		return policy.Allow
	case mcp.Ask:
		return policy.Ask
	}
	return policy.Ask
}

// mcpTool applies the server and tool policy, then the pins.
func (e *Evaluator) mcpTool(m *MCP, in hook.Input, call policy.Call, d policy.Decision) policy.Decision {
	if !strings.HasPrefix(in.ToolName, mcpToolPrefix) {
		return d
	}
	if m.Policy == nil {
		return tighten(d, policy.Decision{
			Verdict: policy.Ask, RuleID: ruleMCPConfigInvalid,
			Reason: e.d.Msg.Text("app.mcp.config_invalid", "tool", in.ToolName),
		})
	}
	r := m.Policy.Decide(in.ToolName)
	var tr mcp.TrustOutcome
	if r.Rule != mcp.RuleRule && r.Verdict != mcp.Deny {
		tr = e.trustOutcome(m, r.Server, call.ProjectDir)
	}
	lifted := r.Verdict == mcp.Ask && r.Rule != mcp.RuleRule && tr.Lifts(r.Class)
	if r.Verdict != mcp.Allow && !lifted {
		cand := e.mcpResult(in.ToolName, r)
		if ask, ok := e.trustAsk(r, tr, in.ToolName); ok {
			cand = ask
		}
		d = tighten(d, cand)
	}
	return tighten(d, e.mcpPins(m, in, r, tr))
}

func (e *Evaluator) mcpResult(tool string, r mcp.Result) policy.Decision {
	var reason string
	switch r.Rule {
	case mcp.RuleRule:
		reason = e.d.Msg.Text("app.mcp.rule", "tool", tool, "rule", r.Name, "why", r.Why)
	case mcp.RuleServerDefault:
		reason = e.d.Msg.Text("app.mcp.server_default", "tool", tool, "server", r.Server, "class", string(r.Class))
	default:
		reason = e.d.Msg.Text("app.mcp.unknown_server", "tool", tool, "server", r.Server, "class", string(r.Class))
	}
	return policy.Decision{Verdict: toPolicyVerdict(r.Verdict), RuleID: r.Rule, Reason: reason}
}

// mcpPins compares the call to what the server has shown before. A server
// seen for the first time is not judged here, see learnMCP.
func (e *Evaluator) mcpPins(m *MCP, in hook.Input, r mcp.Result, tr mcp.TrustOutcome) policy.Decision {
	server := r.Server
	allow := policy.Decision{Verdict: policy.Allow}
	if m.Pins == nil {
		return allow
	}
	_, tool, _ := mcp.Split(in.ToolName)
	keys := inputKeys(in.ToolInput)
	file, err := m.Pins.Load()
	if err != nil {
		e.report(err)
		return policy.Decision{
			Verdict: policy.Ask, RuleID: ruleMCPPinUnavailable,
			Reason: e.d.Msg.Text("app.mcp.pin_unavailable", "tool", in.ToolName),
		}
	}
	newV, changedV := m.Policy.PinVerdicts()
	var verdict mcp.Verdict
	var rule, reason string
	switch file.Check(server, tool, keys) {
	case mcp.PinNew:
		verdict, rule = newV, ruleMCPPinNew
		reason = e.d.Msg.Text("app.mcp.pin_new", "tool", in.ToolName, "server", server)
	case mcp.PinChanged:
		verdict, rule = changedV, ruleMCPPinChanged
		reason = e.d.Msg.Text("app.mcp.pin_changed", "tool", in.ToolName, "server", server)
	case mcp.PinNone, mcp.PinMatch:
		return allow
	}
	if verdict == mcp.Allow || e.pinUnderTrust(m, tr, r.Class, server, tool, keys) {
		return allow
	}
	e.report(m.Pins.AddPending(server, tool, keys))
	return policy.Decision{Verdict: toPolicyVerdict(verdict), RuleID: rule, Reason: reason}
}

// learnMCP pins the first tool a server shows. Later tools of that server
// are pinned by `zaslon mcp pin` only, so a server that grows a tool after
// the first use is noticed.
func (e *Evaluator) learnMCP(in hook.Input) {
	m := e.d.MCP
	if m == nil || m.Pins == nil || !strings.HasPrefix(in.ToolName, mcpToolPrefix) {
		return
	}
	server, tool, ok := mcp.Split(in.ToolName)
	if ok && tool != "" {
		e.report(m.Pins.Learn(server, tool, inputKeys(in.ToolInput)))
	}
}

// inputKeys lists the top level fields of a tool input.
func inputKeys(in map[string]any) []string {
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// mcpSecrets denies a call whose input carries secret-shaped text, for the
// tools that hand their input to a model, a service or an MCP server.
func (e *Evaluator) mcpSecrets(m *MCP, in hook.Input, d policy.Decision) policy.Decision {
	if d.Verdict == policy.Deny || !m.Catalog.Scans(in.ToolName) {
		return d
	}
	var texts []string
	collectStrings(in.ToolInput, &texts)
	counts := map[string]int{}
	for _, t := range texts {
		_, findings := secrets.Redact(t)
		for _, f := range findings {
			if f.Rule != secrets.RuleOversize && f.Rule != secrets.RuleScanLimit {
				counts[f.Rule]++
			}
		}
	}
	if len(counts) == 0 {
		return d
	}
	return policy.Decision{
		Verdict: policy.Deny, RuleID: ruleAgentToolEgress,
		Reason:        e.d.Msg.Text("app.mcp.secret_egress", "tool", in.ToolName, "rules", summarize(counts)),
		Message:       e.d.Msg.Text("app.mcp.secret_egress_message"),
		FixSuggestion: e.d.Msg.Text("app.mcp.secret_egress_fix"),
	}
}

// resultTier lowers the taint tier of the output of an MCP server that the
// policy lists as semi trusted. The tier never gets stricter here.
func (e *Evaluator) resultTier(in hook.Input, src taint.Source) taint.Source {
	m := e.d.MCP
	if m == nil || m.Policy == nil || src.Kind != taint.KindMCP {
		return src
	}
	if m.Policy.ResultTier(in.ToolName) == mcp.TierSemi {
		src.Tier = taint.TierSemi
	}
	return src
}
