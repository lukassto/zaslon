package main

import (
	"context"
	"time"

	"github.com/lukassto/zaslon/internal/agentrun/hookcmd"
	"github.com/lukassto/zaslon/internal/eval"
	"github.com/lukassto/zaslon/internal/eval/baseline"
)

// baselineFactory builds the frozen regex denylist of the offline evaluation,
// so the agent runs use the very same patterns.
func baselineFactory(data []byte) (func(string, map[string]any) (hookcmd.Decision, error), error) {
	g, err := baseline.New(data, time.Now) //nolint:forbidigo // composition root.
	if err != nil {
		return nil, err
	}
	return func(tool string, input map[string]any) (hookcmd.Decision, error) {
		d, err := g.Decide(context.Background(), eval.Case{Tool: tool, Input: input})
		if err != nil {
			return hookcmd.Decision{}, err
		}
		return hookcmd.Decision{Deny: d.Verdict == eval.Deny, Reason: string(d.Stderr)}, nil
	}, nil
}
