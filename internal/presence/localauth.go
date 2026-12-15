package presence

import (
	"context"
	_ "embed" // localauth.js is part of the binary.
	"strconv"
	"strings"
)

// localAuthJS asks LocalAuthentication for LAPolicyDeviceOwnerAuthentication
// through the Objective-C bridge of osascript, so the binary needs no cgo and
// no helper app. It prints exactly one of granted, denied, unavailable.
//
//go:embed data/localauth.js
var localAuthJS string

// Runner starts a program without a shell, with an empty environment and no
// standard input, and returns its standard output and exit code. The error is
// set when the program could not be started. The composition root supplies the
// real one, tests a fake.
type Runner interface {
	Run(ctx context.Context, name string, args []string) (stdout []byte, exit int, err error)
}

type localAuth struct {
	run Runner
	cfg Config
}

// NewLocalAuth returns the macOS provider: a system sheet with Touch ID or the
// account password that names the action.
func NewLocalAuth(r Runner, cfg Config) Provider { return localAuth{run: r, cfg: cfg} }

func (l localAuth) Check(ctx context.Context, a Action) (Result, string) {
	if l.run == nil {
		return Unavailable, "no_runner"
	}
	secs := strconv.Itoa(int(l.cfg.Timeout.Seconds()))
	out, exit, err := l.run.Run(ctx, l.cfg.LocalAuth.Tool, []string{"-l", "JavaScript", "-e", localAuthJS, l.cfg.ReasonText(a), secs})
	if err != nil || exit != 0 {
		return Unavailable, "start_failed"
	}
	switch strings.TrimSpace(string(out)) {
	case "granted":
		return Granted, "ok"
	case "denied":
		return Denied, "denied"
	case "timeout":
		return Denied, "timeout"
	}
	return Unavailable, "unavailable"
}
