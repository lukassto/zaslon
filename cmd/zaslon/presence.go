package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"

	"github.com/lukassto/zaslon/internal/presence"
)

// presenceRunner starts the programs of the system providers. The environment
// is empty on purpose: this process runs with whatever environment the caller
// built, and a variable must not steer the program that shows the prompt or
// the one that says whether the person answered. Standard input is the null
// device.
type presenceRunner struct{}

func (presenceRunner) Run(ctx context.Context, name string, args []string) (stdout []byte, exit int, err error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: a fixed absolute tool from presence.yaml, the arguments are ours
	cmd.Env = []string{}
	var out bytes.Buffer
	cmd.Stdout = &out
	runErr := cmd.Run()
	var ee *exec.ExitError
	switch {
	case runErr == nil:
		return out.Bytes(), 0, nil
	case errors.As(runErr, &ee):
		return out.Bytes(), ee.ExitCode(), nil
	}
	return nil, 0, fmt.Errorf("%s: %w", name, runErr)
}

// presenceChain is the builder the environment uses. Only a test replaces it,
// so that none of them can show a real system prompt.
var presenceChain = realPresenceChain

// realPresenceChain builds the providers of this system in the order of the
// presence configuration. A provider that has no code for the system is left
// out by presence.Build.
func realPresenceChain(cfg presence.Config) presence.Chain {
	run := presenceRunner{}
	return presence.Build(cfg, runtime.GOOS, map[string]presence.Provider{
		presence.LocalAuth: presence.NewLocalAuth(run, cfg),
		presence.Polkit:    presence.NewPolkit(run, cfg, strconv.Itoa(os.Getpid())),
		presence.Terminal:  presence.NewTerminal(),
	})
}
