//go:build !unix

package main

import (
	"os"
	"os/exec"
)

// detach does nothing where there is no session to leave. The command still
// runs without waiting, with its output dropped.
func detach(*exec.Cmd) {}

// endDetached ends the command. Without a process group of its own there is
// nothing wider to end, and a command that is already gone needs no end.
func endDetached(p *os.Process) { _ = p.Kill() }
