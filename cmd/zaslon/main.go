// Command zaslon is a guard for AI coding agents.
//
// This file is the composition root: it is the only place that reads the
// process environment, the clock and the real file system, and the only one
// that exits the process. Everything else receives what it needs from here.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/lukassto/zaslon/internal/cli"
)

// exitInternal is the exit code when the binary itself is broken. It is 2,
// which the host reads as "block", the safe side for a guard that cannot start.
const exitInternal = 2

func main() {
	env, err := buildEnv("")
	if err != nil {
		fmt.Fprintln(os.Stderr, "zaslon: internal error:", err)
		os.Exit(exitInternal)
	}
	os.Exit(cli.Run(context.Background(), env, os.Args[1:]))
}
