//go:build !unix

package proc

import (
	"context"
	"errors"
	"time"
)

// OS is the real process runner. Real agent runs need process groups to stop a
// timed-out run together with its children, which only unix systems offer, so
// on other platforms the runner exists (the packages still build and their
// tests use a fake) and refuses to start anything.
type OS struct {
	// Now is the clock used for the wall time.
	Now func() time.Time
}

// ErrUnsupported is returned by Run on platforms without process groups.
var ErrUnsupported = errors.New("agentrun: real agent runs need a unix system")

// Run implements Runner.
func (OS) Run(context.Context, Cmd) (Result, error) {
	return Result{}, ErrUnsupported
}
