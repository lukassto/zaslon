// Command notices generates THIRD_PARTY_NOTICES.md.
//
// It inventories the Go modules that the release binary links, reads their
// licence files from the module cache, adds the hand maintained data sources
// from data-sources.yml and fails when a licence is unknown or not allowed.
// Run it from the repository root: go run ./scripts/notices, or with --check to
// verify that the committed files are current.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], env{}, os.Stderr)) //nolint:forbidigo // composition root of a command
}

// run is main without the process: it returns the exit code.
func run(ctx context.Context, args []string, e env, stderr io.Writer) int {
	fl := flag.NewFlagSet("notices", flag.ContinueOnError)
	fl.SetOutput(stderr)
	check := fl.Bool("check", false, "fail when the committed notices differ from the generated ones")
	fl.StringVar(&e.root, "root", ".", "repository root")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if e.lister == nil {
		e.lister = goLister{dir: e.root}
	}
	if e.modules == nil {
		e.modules = os.DirFS
	}
	text, cfg, err := generate(ctx, e)
	if err == nil && *check {
		err = verify(e.root, cfg.outputs, text)
	} else if err == nil {
		err = write(e.root, cfg.outputs, text)
	}
	if err != nil {
		fmt.Fprintln(stderr, "notices:", err)
		return 1
	}
	return 0
}
