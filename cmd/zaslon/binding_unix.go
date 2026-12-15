//go:build !windows

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// psTool is absolute: the PATH of the caller must not pick the program that
// names the terminal.
const psTool = "/bin/ps"

// ttyBinding names the controlling terminal of this process together with its
// session, the user and the boot, like the tty_tickets of sudo: a grace window
// made on one terminal is no good on another, in another session, for another
// user or after a reboot. It is "" for a process without a controlling
// terminal, such as the Bash tool of an agent, and then there is no window.
func ttyBinding() string {
	f, err := os.OpenFile(ttyPath, os.O_RDWR, 0) // fails with ENXIO without a controlling terminal
	if err != nil {
		return ""
	}
	_ = f.Close()
	out, err := exec.CommandContext(context.Background(), psTool, "-o", "tty=", "-p", strconv.Itoa(os.Getpid())).Output() //nolint:gosec // G204: a fixed absolute tool, the argument is our own process id
	if err != nil {
		return ""
	}
	dev := strings.TrimSpace(string(out))
	boot := bootID()
	sid, serr := sessionID()
	if dev == "" || strings.Contains(dev, "?") || dev == "-" || boot == "" || serr != nil {
		return ""
	}
	return fmt.Sprintf("tty=%s;sid=%d;uid=%d;boot=%s", dev, sid, os.Geteuid(), boot)
}
