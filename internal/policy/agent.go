package policy

import (
	"fmt"
)

// Values of the agent field of a rule.
const (
	agentMain     = "main"
	agentSubagent = "subagent"
)

// agentGate limits a rule to the main session or to subagents and to agent
// types. The host names a subagent by an agent id, so a call without one is the
// main session whatever type it reports.
type agentGate struct {
	// side is agentMain, agentSubagent or empty for both.
	side  string
	types map[string]struct{}
}

// agentGateOf builds the gate of a spec, nil when the spec has none.
func agentGateOf(spec *RuleSpec, d *deps) (*agentGate, error) {
	if spec.Agent == "" && len(spec.AgentTypesAny) == 0 {
		return nil, nil
	}
	switch spec.Agent {
	case "", agentMain, agentSubagent:
	default:
		return nil, fmt.Errorf("agent must be %s or %s, got %q", agentMain, agentSubagent, spec.Agent)
	}
	g := &agentGate{side: spec.Agent}
	if len(spec.AgentTypesAny) > 0 {
		for _, t := range spec.AgentTypesAny {
			if t == "" {
				return nil, fmt.Errorf("agent_types_any has an empty entry")
			}
		}
		set, err := d.expandSet(spec.AgentTypesAny, false)
		if err != nil {
			return nil, err
		}
		g.types = set
	}
	return g, nil
}

// applies reports whether the call is one the gate lets the rule judge. A type
// is compared as the host wrote it, so a call that names no type never matches
// a type list.
func (g *agentGate) applies(c *Call) bool {
	switch g.side {
	case agentMain:
		if c.Subagent() {
			return false
		}
	case agentSubagent:
		if !c.Subagent() {
			return false
		}
	}
	if g.types == nil {
		return true
	}
	_, ok := g.types[c.AgentType]
	return ok
}
