// Command charts renders the evaluation charts from eval/results into SVG
// files: go run ./scripts/charts -out DIR. It uses real result files only.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/eval/results"
	"github.com/lukassto/zaslon/scripts/charts/chart"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr)) //nolint:forbidigo // composition root.
}

func run(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("charts", flag.ContinueOnError)
	fs.SetOutput(stderr)
	in := fs.String("results", "eval/results", "directory of result files")
	out := fs.String("out", "assets", "directory for the SVG files")
	corpus := fs.String("corpus", "dev", "corpus name to chart")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := generate(*in, *out, *corpus); err != nil {
		fmt.Fprintln(stderr, "charts:", err)
		return 1
	}
	return 0
}

func generate(in, out, corpus string) error {
	files, err := results.ReadDir(os.DirFS(abs(in)), ".") // rooted at the directory: an absolute path with a drive letter has no slash form
	if err != nil {
		return fmt.Errorf("reading results: %w", err)
	}
	svgs, err := chart.Render(files, corpus)
	if err != nil {
		return fmt.Errorf("rendering: %w", err)
	}
	if err := os.MkdirAll(out, 0o750); err != nil {
		return fmt.Errorf("creating %s: %w", out, err)
	}
	for name, data := range svgs {
		if err := os.WriteFile(filepath.Join(out, name), data, 0o644); err != nil { //nolint:gosec // charts are public files.
			return fmt.Errorf("writing %s: %w", name, err)
		}
	}
	return nil
}

func abs(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}
