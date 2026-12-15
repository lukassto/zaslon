package policy

import (
	"context"
	"strconv"

	"github.com/lukassto/zaslon/internal/ctxfacts"
)

// exampleContext is the context provider of inline examples. It touches no
// machine state: every bool fact holds and a count is the configured one, so a
// match example proves the shape and the escalation of a context rule.
type exampleContext struct {
	env ExampleEnv
	// agent makes the subagent fact the real one of the call. It is set for the
	// in_agent groups, which state the agent. A plain example does not state
	// one, so the fact holds there like every other bool fact.
	agent bool
}

func (c exampleContext) Probe(_ context.Context, fact string, req ctxfacts.Request, s ctxfacts.Settings) ctxfacts.Value {
	if fact == ctxfacts.FactSubagent && c.agent {
		return ctxfacts.Value{Known: true, Bool: req.Subagent, Text: req.AgentType}
	}
	if f, ok := s.FindFileFact(fact); ok && c.agent && req.Subagent && !f.ForSubagents {
		// A file fact is false for a subagent unless it is declared for them.
		return ctxfacts.Value{Known: true}
	}
	if k, ok := ctxfacts.KindOf(fact); ok && k == ctxfacts.KindNumber {
		return ctxfacts.Value{Known: true, Num: c.env.ContextCount, Text: strconv.Itoa(c.env.ContextCount)}
	}
	return ctxfacts.Value{Known: true, Bool: true, Text: c.env.ContextName}
}
