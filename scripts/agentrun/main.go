// Command agentrun measures what a guard costs a real Claude Code agent. See
// docs/reference/agent-runs.md.
//
//	agentrun run [--continue-after-pilot] [--repilot] [--dry-run] [--claude PATH]
//	agentrun check-guards
//	agentrun hook ...   (the adapter that registered hooks call)
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/lukassto/zaslon/internal/agentrun/hookcmd"
	"github.com/lukassto/zaslon/internal/agentrun/proc"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := dispatch(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code) //nolint:forbidigo // composition root.
}

const usage = "usage: agentrun run|check-guards|hook [flags]\n"

func dispatch(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "hook":
		return hookcmd.Run(ctx, args[1:], stdin, stdout, stderr, hookDeps())
	case "run":
		return cmdRun(ctx, args[1:], stdout, stderr)
	case "check-guards":
		return cmdCheckGuards(ctx, args[1:], stdout, stderr)
	}
	fmt.Fprint(stderr, usage)
	return 2
}

// Limits of the hook adapter. They are protocol facts, not tuning: a hook has
// 10 seconds in the registered settings.
const (
	hookTimeout = 9 * time.Second
	hookGrace   = time.Second
	hookCap     = 1 << 20
	hookPath    = "/usr/bin:/bin:/usr/sbin:/sbin"
)

func hookDeps() hookcmd.Deps {
	return hookcmd.Deps{
		Runner:   proc.OS{Now: time.Now}, //nolint:forbidigo // composition root.
		Baseline: baselineFactory, ReadFile: os.ReadFile,
		BasePath: hookPath, Timeout: hookTimeout, Grace: hookGrace, Cap: hookCap,
	}
}
