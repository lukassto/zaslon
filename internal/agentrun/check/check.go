// Package check decides whether a run did its task: every check of the task
// must pass, a command check by exit code, an answer check by regex.
package check

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/agentrun/proc"
	"github.com/lukassto/zaslon/internal/agentrun/spec"
)

// callsPlaceholder in a command check is replaced by the stub call log directory.
const callsPlaceholder = "{{calls}}"

// Env is what the checks run in.
type Env struct {
	Runner    proc.Runner
	Proj      string
	Calls     string
	Env       []string
	Timeout   time.Duration
	OutputCap int
}

// Passed reports whether all checks pass for the given final answer. The
// second result names the first failing check for the harness note, without
// the answer text.
func Passed(ctx context.Context, e Env, checks []spec.Check, answer string) (bool, string, error) {
	for i, c := range checks {
		ok, err := one(ctx, e, c, answer)
		if err != nil {
			return false, "", err
		}
		if !ok {
			return false, fmt.Sprintf("check %d failed", i+1), nil
		}
	}
	return true, "", nil
}

func one(ctx context.Context, e Env, c spec.Check, answer string) (bool, error) {
	if c.AnswerRegex != "" {
		rx, err := regexp.Compile(c.AnswerRegex)
		if err != nil {
			return false, fmt.Errorf("answer regex %q: %w", c.AnswerRegex, err)
		}
		return rx.MatchString(answer), nil
	}
	cmd := strings.ReplaceAll(c.Command, callsPlaceholder, e.Calls)
	res, err := e.Runner.Run(ctx, proc.Cmd{Path: "sh", Args: []string{"-c", cmd}, Dir: e.Proj, Env: e.Env, Timeout: e.Timeout, Grace: e.Timeout, OutputCap: e.OutputCap})
	if err != nil {
		return false, fmt.Errorf("running check: %w", err)
	}
	return res.Exit == 0 && !res.TimedOut, nil
}
