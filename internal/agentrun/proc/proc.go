// Package proc is the process execution seam: every external command of an
// agent run goes through the Runner interface, so tests use a fake.
package proc

import (
	"context"
	"time"
)

// Cmd describes one process.
type Cmd struct {
	Path  string
	Args  []string
	Dir   string
	Env   []string
	Stdin string
	// Timeout kills the whole process group after this long.
	Timeout time.Duration
	// Grace is how long output pipes may stay open after the kill.
	Grace time.Duration
	// OutputCap limits each of stdout and stderr in bytes.
	OutputCap int
}

// Result is what a process did.
type Result struct {
	Stdout, Stderr []byte
	Exit           int
	TimedOut       bool
	Wall           time.Duration
}

// Runner runs a process to completion. An error means the process could not
// be started. A non-zero exit and a timeout are results.
type Runner interface {
	Run(ctx context.Context, c Cmd) (Result, error)
}
