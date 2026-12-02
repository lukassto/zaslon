package policy

import (
	"context"
	"strconv"

	"github.com/lukassto/zaslon/internal/ctxfacts"
)

// exampleContext is the context provider of inline examples. It touches no
// machine state: every bool fact holds and a count is the configured one, so a
// match example proves the shape and the escalation of a context rule.
type exampleContext struct{ env ExampleEnv }

func (c exampleContext) Probe(_ context.Context, fact string, _ ctxfacts.Request, _ ctxfacts.Settings) ctxfacts.Value {
	if k, ok := ctxfacts.KindOf(fact); ok && k == ctxfacts.KindNumber {
		return ctxfacts.Value{Known: true, Num: c.env.ContextCount, Text: strconv.Itoa(c.env.ContextCount)}
	}
	return ctxfacts.Value{Known: true, Bool: true, Text: c.env.ContextName}
}
