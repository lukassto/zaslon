//go:build linux

package main

import (
	"os"
	"strings"
	"syscall"
)

// bootID is the random id of this boot of the kernel.
func bootID() string {
	raw, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// sessionID is the session of this process. The syscall package of Linux has
// no wrapper for getsid.
func sessionID() (int, error) {
	sid, _, errno := syscall.RawSyscall(syscall.SYS_GETSID, 0, 0, 0)
	if errno != 0 {
		return 0, errno
	}
	return int(sid), nil
}
