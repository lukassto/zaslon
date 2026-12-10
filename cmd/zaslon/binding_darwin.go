//go:build darwin

package main

import (
	"encoding/hex"
	"syscall"
)

// bootID is the boot time of the kernel, opaque and the same until a reboot.
func bootID() string {
	raw, err := syscall.Sysctl("kern.boottime")
	if err != nil || raw == "" {
		return ""
	}
	return hex.EncodeToString([]byte(raw))
}

// sessionID is the session of this process.
func sessionID() (int, error) { return syscall.Getsid(0) }
