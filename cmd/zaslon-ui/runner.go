package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/lukassto/zaslon/internal/uiapp"
)

// execRunner starts the zaslon binary. Standard input is the null device, as
// the guard commands with --ui-confirmed require, and the grace token goes
// through descriptor 3, never through an argument or the environment.
type execRunner struct{ bin string }

func (r execRunner) Run(ctx context.Context, c uiapp.Cmd) (uiapp.Result, error) {
	cmd := exec.CommandContext(ctx, r.bin, c.Args...) //nolint:gosec // G204: the binary is the zaslon next to this one, the arguments are built by the backend
	cmd.Env = append(os.Environ(), c.Env...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if c.Fd3 != nil {
		rd, wr, err := os.Pipe()
		if err != nil {
			return uiapp.Result{}, fmt.Errorf("grace pipe: %w", err)
		}
		_, werr := wr.WriteString(*c.Fd3)
		_ = wr.Close()
		defer func() { _ = rd.Close() }()
		if werr != nil {
			return uiapp.Result{}, fmt.Errorf("grace pipe: %w", werr)
		}
		cmd.ExtraFiles = []*os.File{rd}
	}
	err := cmd.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return uiapp.Result{Stdout: out.Bytes(), Stderr: errb.Bytes()}, nil
	case errors.As(err, &ee):
		return uiapp.Result{Stdout: out.Bytes(), Stderr: errb.Bytes(), Exit: ee.ExitCode()}, nil
	}
	return uiapp.Result{}, fmt.Errorf("run %s: %w", r.bin, err)
}
