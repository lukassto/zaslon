//go:build !windows

package popup

import (
	"os"
	"syscall"
)

// endProcess hands the signal back to the system, which ends the process as it would have.
func endProcess() { _ = syscall.Kill(os.Getpid(), syscall.SIGTERM) }
