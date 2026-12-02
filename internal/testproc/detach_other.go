//go:build !windows

package testproc

import "os/exec"

// detach does nothing: a test process without a controlling terminal passes
// that on to its children, and a CI machine has none.
func detach(*exec.Cmd) {}
