//go:build unix

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// detach puts the command in a session of its own.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// endDetached ends the process group of a command that detach started. The
// command leads a group of its own, so a shell script ends together with the
// programs it is waiting for, which killing the shell alone would leave
// running. A group that is already gone has nothing left to end, so the error
// is dropped.
func endDetached(p *os.Process) { _ = syscall.Kill(-p.Pid, syscall.SIGKILL) }
