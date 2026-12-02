package hookguard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/lukassto/zaslon/internal/eval"
)

// killWait is how long Run waits for the pipes after the context ended.
const killWait = 2 * time.Second

// ExecProcess returns a Process that starts a real operating system process.
// The clock measures from before the start to after the exit, so process
// spawn is part of the time. The environment is exactly Spec.Env.
func ExecProcess(clock func() time.Time) Process {
	return func(ctx context.Context, s Spec) (Result, error) {
		cmd := exec.CommandContext(ctx, s.Path, s.Args...) //nolint:gosec // the path is configuration, the harness runs the guard under test.
		cmd.Dir, cmd.Env = s.Dir, s.Env
		cmd.Stdin = bytes.NewReader(s.Stdin)
		// A killed tool may leave grandchildren holding the pipes, so Run
		// would wait for them. The delay bounds that wait.
		cmd.WaitDelay = killWait
		out, errb := &eval.Capped{Max: s.Cap}, &eval.Capped{Max: s.Cap}
		cmd.Stdout, cmd.Stderr = out, errb
		start := clock()
		err := cmd.Run()
		res := Result{Stdout: out.Bytes(), Stderr: errb.Bytes(), Truncated: out.Truncated() || errb.Truncated(), Wall: clock().Sub(start)}
		var ee *exec.ExitError
		switch {
		case err == nil:
		case errors.As(err, &ee):
			res.Exit = ee.ExitCode()
			if ctx.Err() != nil {
				return res, fmt.Errorf("process ended by context: %w", ctx.Err())
			}
		default:
			return res, fmt.Errorf("starting process: %w", err)
		}
		return res, nil
	}
}
