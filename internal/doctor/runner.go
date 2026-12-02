package doctor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// Runner runs an external command and returns its standard output. It is an
// interface so tests do not need a real Claude Code.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

// Command is a process the self test starts.
type Command struct {
	// Argv is the program and its arguments. No shell is involved.
	Argv []string
	// Dir is the working directory.
	Dir string
	// Env is the complete environment of the process. Nothing is inherited.
	Env []string
	// Stdin is what the process reads.
	Stdin []byte
	// MaxOutput caps stdout and stderr each, in bytes.
	MaxOutput int
}

// CommandResult is what a finished process left behind.
type CommandResult struct {
	Stdout, Stderr []byte
	ExitCode       int
	// Truncated is true when stdout or stderr hit the cap.
	Truncated bool
}

// CommandRunner starts a process with a given environment and input. A
// process that ran and exited with a non-zero code is a result, not an error.
// An error means it could not be started or the context ended first.
type CommandRunner interface {
	RunCommand(ctx context.Context, c Command) (CommandResult, error)
}

// ExecRunner is the Runner that starts real processes.
type ExecRunner struct{}

// limitWriter keeps the first limit bytes and drops the rest.
type limitWriter struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (l *limitWriter) Write(p []byte) (int, error) {
	room := l.limit - l.buf.Len()
	if room < len(p) {
		l.truncated = true
	}
	if room > 0 {
		l.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

// Run implements Runner.
func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G304: callers pass fixed command names, never agent input
	out := limitWriter{limit: MustDefaults().Host.MaxCommandOutput}
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return out.buf.Bytes(), fmt.Errorf("run %s: %w", name, err)
	}
	return out.buf.Bytes(), nil
}

// ExecCommandRunner is the CommandRunner that starts real processes.
type ExecCommandRunner struct{}

// killDelay is how long a process that ignores the end of its context gets
// before its pipes are closed and Run returns.
const killDelay = time.Second

// RunCommand implements CommandRunner.
func (ExecCommandRunner) RunCommand(ctx context.Context, c Command) (CommandResult, error) {
	if len(c.Argv) == 0 {
		return CommandResult{}, errors.New("no command to run")
	}
	cmd := exec.CommandContext(ctx, c.Argv[0], c.Argv[1:]...) //nolint:gosec // G204: the command is the hook the user registered, that is what the test runs
	cmd.Dir = c.Dir
	// A non-nil empty slice is an empty environment, nil would inherit ours.
	cmd.Env = append([]string{}, c.Env...)
	cmd.Stdin = bytes.NewReader(c.Stdin)
	cmd.WaitDelay = killDelay
	stdout, stderr := limitWriter{limit: c.MaxOutput}, limitWriter{limit: c.MaxOutput}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	res := CommandResult{
		Stdout: stdout.buf.Bytes(), Stderr: stderr.buf.Bytes(),
		Truncated: stdout.truncated || stderr.truncated,
	}
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return res, fmt.Errorf("run %s: %w", c.Argv[0], ctx.Err())
	case errors.As(err, &exit):
		res.ExitCode = exit.ExitCode()
		return res, nil
	case err != nil:
		return res, fmt.Errorf("run %s: %w", c.Argv[0], err)
	}
	return res, nil
}
