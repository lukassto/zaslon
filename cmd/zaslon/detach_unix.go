//go:build unix

package main

import (
	"os/exec"
	"syscall"
)

// detach puts the command in a session of its own.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
