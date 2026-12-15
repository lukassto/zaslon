//go:build darwin

package main

import (
	"encoding/hex"
	"fmt"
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
func sessionID() (int, error) {
	sid, err := syscall.Getsid(0)
	if err != nil {
		return 0, fmt.Errorf("getsid: %w", err)
	}
	return sid, nil
}
