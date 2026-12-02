package testproc

import (
	"os/exec"
	"syscall"
)

// detachedProcess is the process creation flag DETACHED_PROCESS: the child has
// no console, so opening CONIN$ fails the way /dev/tty fails without a
// controlling terminal. Standard handles that the test passes still work.
const detachedProcess = 0x00000008

func detach(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= detachedProcess
}
