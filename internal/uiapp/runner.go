package uiapp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// Cmd is one run of the zaslon binary.
type Cmd struct {
	Args []string
	// Env is added to the environment of the run.
	Env []string
	// Fd3 is handed to the run on descriptor 3 (the grace token), nil for none.
	Fd3 *string
}

// Result is what a run printed.
type Result struct {
	Stdout []byte
	Stderr []byte
	Exit   int
}

// Runner starts the zaslon binary with standard input from the null device. A
// fake stands in for it in tests.
type Runner interface {
	Run(ctx context.Context, c Cmd) (Result, error)
}

// run starts a command with the configured time limit.
func (b *Backend) run(ctx context.Context, c Cmd) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(b.cfg.Run.TimeoutSeconds)*time.Second)
	defer cancel()
	res, err := b.deps.Run.Run(ctx, c)
	if err != nil {
		b.logf("run_failed", "error_class", "exec")
		return res, uiapi.Fail(uiapi.CodeUnavailable, "the zaslon command could not run")
	}
	return res, nil
}

// cliError is the error document of the guard commands: {"schema":1,"error":{...}}.
type cliError struct {
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// decodeCLI turns the output of a guard command into out, or into the error
// the document names. A command that exits non-zero without a document is an
// unavailable error that carries no output.
func decodeCLI(res Result, out any) error {
	var e cliError
	if json.Unmarshal(res.Stdout, &e) == nil && e.Error != nil {
		return fromCLICode(e.Error.Code, e.Error.Message)
	}
	if res.Exit != 0 {
		return uiapi.Fail(uiapi.CodeUnavailable, fmt.Sprintf("the zaslon command exited with %d", res.Exit))
	}
	if err := json.Unmarshal(res.Stdout, out); err != nil {
		return uiapi.Fail(uiapi.CodeInternal, "the zaslon command printed no valid document")
	}
	return nil
}

// fromCLICode maps the stable codes of the guard commands to API codes.
func fromCLICode(code, msg string) error {
	switch code {
	case "presence_required":
		return uiapi.Fail(uiapi.CodePresenceRequired, msg)
	case "presence_denied":
		return uiapi.Fail(uiapi.CodePresenceDenied, msg)
	case "unknown_suggestion", "not_dismissed":
		return uiapi.Fail(uiapi.CodeNotFound, msg)
	case "not_valid", "dismissed":
		return uiapi.Fail(uiapi.CodeConflict, msg)
	case "rate_limited", "store_full":
		return uiapi.Fail(uiapi.CodeRateLimited, msg)
	case "refused_agent", "refused_hook", "refused_stdin", "factor_required", "audit_unavailable", "no_log":
		return uiapi.Fail(uiapi.CodeRefused, msg)
	}
	return uiapi.Fail(uiapi.CodeInternal, msg)
}
