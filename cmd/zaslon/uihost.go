package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
)

// uiHost starts the dashboard binary. The hook binary has no code that
// listens on a socket: zaslon-ui is a separate program, and this only runs it.
type uiHost struct{}

func (uiHost) Foreground(ctx context.Context, bin string, args []string) int {
	// Ctrl-C reaches both processes. Like a shell with a foreground job, this one
	// waits: zaslon-ui shuts down on the interrupt and removes its instance record,
	// and the prompt comes back only after that.
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)
	cmd := exec.CommandContext(ctx, bin, args...) //nolint:gosec // G204: the zaslon-ui next to this binary, arguments built by the ui command
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ee):
		return ee.ExitCode()
	}
	return 1
}

func (uiHost) Remove(path string) error {
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return nil
}

func (uiHost) Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
