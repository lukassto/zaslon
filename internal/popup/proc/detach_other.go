//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package proc

import "os/exec"

// Detach has no session to start here. The popup only runs on macOS; on
// other systems its tools do not exist and every start fails closed.
func Detach(*exec.Cmd) {}

// KillGroup kills the process itself, as there is no process group here.
func KillGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
