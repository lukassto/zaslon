// Package testproc prepares the child processes that end to end tests start.
//
// A test that runs the real binary must never inherit what a person would
// have: a console to answer a confirmation prompt on, or a pipe that a grand
// child can hold open after the binary has exited. Both make a test wait for
// ever on a CI machine that happens to have a console, so every such test
// calls [Isolate] before it starts the command.
package testproc

import (
	"os/exec"
	"time"
)

// waitDelay is how long Wait lets the output pipes drain after the process
// has exited, before it closes them and returns.
const waitDelay = 10 * time.Second

// Isolate detaches cmd from the console of the test process, where the
// platform has one, and bounds the wait on its output pipes.
func Isolate(cmd *exec.Cmd) {
	detach(cmd)
	cmd.WaitDelay = waitDelay
}
