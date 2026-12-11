//go:build !unix

package main

import "os/exec"

// detach does nothing where there is no session to leave. The command still
// runs without waiting, with its output dropped.
func detach(*exec.Cmd) {}
