package osfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Git runs the git program for read-only measurements. It never goes through
// a shell, never prompts and never pages.
type Git struct {
	// Env is the environment of the git process. The composition root passes
	// the process environment, tests pass what they need.
	Env []string
}

// gitEnv is added to the environment of every run: no prompt for credentials
// or a terminal, no pager, no system or user configuration that could name a
// program to run, and plain English output.
func gitEnv() []string {
	return []string{
		"GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_SYSTEM=" + os.DevNull,
		"GIT_OPTIONAL_LOCKS=0", "LC_ALL=C",
	}
}

// gitFlags are placed before the verb: no file system monitor, no hooks, no
// pager, no optional lock.
func gitFlags() []string {
	return []string{
		"--no-optional-locks", "-c", "core.fsmonitor=false",
		"-c", "core.hooksPath=" + os.DevNull, "-c", "core.pager=cat",
	}
}

// cleanEnv drops every inherited GIT_* variable, because GIT_EXTERNAL_DIFF,
// GIT_SSH_COMMAND, GIT_ASKPASS or GIT_CONFIG_PARAMETERS can name a program.
func cleanEnv(env []string) []string {
	out := make([]string, 0, len(env)+8)
	for _, e := range env {
		if !strings.HasPrefix(e, "GIT_") {
			out = append(out, e)
		}
	}
	return append(out, gitEnv()...)
}

// capWriter keeps the first limit bytes and drops the rest.
type capWriter struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (w *capWriter) Write(p []byte) (int, error) {
	room := w.limit - w.buf.Len()
	if len(p) > room {
		w.truncated = true
		p = p[:max(room, 0)]
		w.buf.Write(p)
		return len(p), errOutputLimit
	}
	w.buf.Write(p)
	return len(p), nil
}

var errOutputLimit = errors.New("output limit reached")

// Run runs git with args in dir and returns at most limit bytes of its
// standard output. A run that hits the limit is stopped and reported as
// truncated, not as an error. The context's deadline kills the process.
func (g Git) Run(ctx context.Context, dir string, args []string, limit int) (out []byte, truncated bool, err error) {
	if err := checkRepo(dir, args); err != nil {
		return nil, false, err
	}
	full := append([]string{"-C", dir}, gitFlags()...)
	cmd := exec.CommandContext(ctx, "git", append(full, args...)...) //nolint:gosec // fixed program name, arguments are checked by the caller
	cmd.Env = cleanEnv(g.Env)
	w := &capWriter{limit: limit}
	cmd.Stdout = w
	cmd.Stdin = nil
	runErr := cmd.Run()
	if w.truncated {
		return w.buf.Bytes(), true, nil
	}
	if runErr != nil {
		return nil, false, fmt.Errorf("git %s: %w", firstWord(args), runErr)
	}
	return w.buf.Bytes(), false, nil
}

// firstWord names the git verb for an error message, skipping option words.
func firstWord(args []string) string {
	for _, a := range args {
		if a != "" && a[0] != '-' && !strings.Contains(a, "=") {
			return a
		}
	}
	return ""
}
