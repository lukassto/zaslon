//go:build !windows && !darwin && !linux

package main

import "errors"

// bootID is empty where there is no way to name the boot, which leaves the
// system without a grace window.
func bootID() string { return "" }

// sessionID reports an error, so these systems get no window.
func sessionID() (int, error) { return 0, errors.New("no session id on this system") }
