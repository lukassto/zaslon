//go:build windows

package popup

import "os"

// endProcess ends this process: Windows has no signal to hand back.
func endProcess() {
	if p, err := os.FindProcess(os.Getpid()); err == nil {
		_ = p.Kill()
	}
}
