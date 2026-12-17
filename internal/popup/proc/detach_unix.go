//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package proc

import (
	"os/exec"
	"syscall"
)

// Detach starts cmd in its own session, so it outlives the hook and a signal
// to the hook's process group does not reach it.
func Detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// KillGroup kills the whole process group that Detach started for cmd.
func KillGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
