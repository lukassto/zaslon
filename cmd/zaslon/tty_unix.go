//go:build !windows

package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ttyPath is the controlling terminal, the one place a person can answer.
const ttyPath = "/dev/tty"

// sttyTool switches the echo of the terminal. The standard library has no
// portable call for it, and stty is on every system with a terminal.
const sttyTool = "stty"

func openPlatformTerminal() (*terminal, error) {
	f, err := os.OpenFile(ttyPath, os.O_RDWR, 0)
	if err != nil {
		return nil, err //nolint:wrapcheck // openTerminal adds the context
	}
	return &terminal{in: f, out: f, echo: sttyEcho{tty: f}, closeAll: closeFiles(f)}, nil
}

// sttyEcho controls the echo with stty on the terminal file.
type sttyEcho struct{ tty *os.File }

func (s sttyEcho) Off() (func(), error) {
	saved, err := sttyRun(s.tty, "-g")
	if err != nil {
		return nil, err
	}
	if _, err := sttyRun(s.tty, "-echo"); err != nil {
		return nil, err
	}
	return func() { _, _ = sttyRun(s.tty, strings.TrimSpace(saved)) }, nil
}

// sttyRun runs stty with the terminal as its standard input.
func sttyRun(tty *os.File, args ...string) (string, error) {
	cmd := exec.CommandContext(context.Background(), sttyTool, args...) //nolint:gosec // G204: a fixed tool and fixed arguments, the saved settings come from stty itself
	cmd.Stdin = tty
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s: %w", sttyTool, err)
	}
	return out.String(), nil
}
