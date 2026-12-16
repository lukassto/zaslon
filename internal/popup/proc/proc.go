// Package proc starts the outside programs the popup needs (osascript,
// afplay) without a shell, with a hard timeout and no standard input.
package proc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// Default locations of the macOS tools.
const (
	Osascript = "/usr/bin/osascript"
	Afplay    = "/usr/bin/afplay"
)

// ErrTimeout is returned when a program did not end in time and was killed.
var ErrTimeout = errors.New("process timed out")

// Result is how a program ended.
type Result struct {
	Code           int
	Stdout, Stderr string
}

// Runner runs a program to its end. The first argument is the program.
type Runner func(args []string, timeout time.Duration) (Result, error)

// Run is the real [Runner]: no shell, stdin from the null device, killed at the timeout.
func Run(args []string, timeout time.Duration) (Result, error) {
	return RunEnv(args, timeout, nil, "")
}

// RunEnv is [Run] with an exact environment (nil keeps the caller's) and optional standard input.
func RunEnv(args []string, timeout time.Duration, env []string, stdin string) (Result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...) //nolint:gosec // the program is a fixed tool or the configured guard
	var out, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr, cmd.Env = &out, &errBuf, env
	if stdin != "" {
		cmd.Stdin = bytes.NewBufferString(stdin)
	}
	err := cmd.Run()
	if ctx.Err() != nil {
		return Result{}, ErrTimeout
	}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		return Result{Code: exit.ExitCode(), Stdout: out.String(), Stderr: errBuf.String()}, nil
	case err != nil:
		return Result{}, fmt.Errorf("start %s: %w", args[0], err)
	}
	return Result{Stdout: out.String(), Stderr: errBuf.String()}, nil
}
