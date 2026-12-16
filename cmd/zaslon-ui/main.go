// Command zaslon-ui serves the dashboard on 127.0.0.1. Start it with
// `zaslon ui`, which resolves the places of the guard and passes them on.
//
// This file is the composition root of the dashboard: the only place that
// reads the environment, the clock and the real file system.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
)

const exitUsage = 2

func main() { os.Exit(runMain()) }

// runMain is main without the exit, so the signal handler is released first.
func runMain() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
}

// options are the flags that `zaslon ui` passes.
type options struct {
	stateDir, auditFile, configDir, policyFile string
	zaslon, zaslonVersion, managedConfig       string
	port                                       int
	noOpen, showVersion, mcpAnalyst            bool
}

func parseFlags(args []string, errw io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("zaslon-ui", flag.ContinueOnError)
	fs.SetOutput(errw)
	fs.StringVar(&o.stateDir, "state-dir", "", "state directory of the guard")
	fs.StringVar(&o.auditFile, "audit-file", "", "audit log")
	fs.StringVar(&o.configDir, "config-dir", "", "config directory of the guard")
	fs.StringVar(&o.policyFile, "policy-file", "", "user policy file")
	fs.StringVar(&o.zaslon, "zaslon", "", "the zaslon binary")
	fs.StringVar(&o.zaslonVersion, "zaslon-version", "", "version of the zaslon binary that started this one")
	fs.StringVar(&o.managedConfig, "managed-config", "", "managed config file of the guard, if there is one")
	fs.IntVar(&o.port, "port", 0, "port to try first (a random free one otherwise)")
	fs.BoolVar(&o.noOpen, "no-open", false, "do not open a browser")
	fs.BoolVar(&o.mcpAnalyst, "mcp-analyst", false, "serve the analyst MCP server on standard input and output instead of the dashboard")
	fs.BoolVar(&o.showVersion, "version", false, "print the version")
	if err := fs.Parse(args); err != nil {
		return o, fmt.Errorf("flags: %w", err)
	}
	return o, nil
}

// complete says whether `zaslon ui` passed every place of the guard.
func (o options) complete() bool {
	return o.stateDir != "" && o.auditFile != "" && o.configDir != "" && o.policyFile != "" && o.zaslon != ""
}

func run(ctx context.Context, args []string, in io.Reader, out, errw io.Writer) int {
	o, err := parseFlags(args, errw)
	if err != nil {
		return exitUsage
	}
	if o.showVersion {
		_, _ = fmt.Fprintln(out, versionOf())
		return 0
	}
	if !o.complete() {
		_, _ = fmt.Fprintln(errw, "zaslon-ui: start the dashboard with: zaslon ui")
		return exitUsage
	}
	if o.zaslonVersion != versionOf() {
		_, _ = fmt.Fprintf(errw, "zaslon-ui: version %s does not match zaslon %s, run: zaslon update\n", versionOf(), o.zaslonVersion)
		return 1
	}
	var serr error
	if o.mcpAnalyst {
		serr = serveAnalyst(ctx, o, in, out)
	} else {
		serr = serve(ctx, o, out, errw)
	}
	if serr != nil {
		_, _ = fmt.Fprintln(errw, "zaslon-ui:", serr)
		return 1
	}
	return 0
}
