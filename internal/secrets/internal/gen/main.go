// Command gen turns the vendored gitleaks rule file into data/rules_gen.json.
//
// It lives in the main module, because the module already carries the TOML
// parser and the generator is a separate command, so nothing of it is linked
// into the Zaslon binary. Run it with
//
//	go generate ./internal/secrets
//
// or directly from the repository root:
//
//	go run ./internal/secrets/internal/gen \
//	    -in internal/secrets/third_party/gitleaks/gitleaks.toml \
//	    -version v8.30.1 -out internal/secrets/data/rules_gen.json
//
// The output depends only on the input bytes, so a drift test can run the
// generator again and compare.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
)

func main() {
	//nolint:forbidigo // The entry point of a command line tool has to turn the result into an exit code.
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the generator and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gen", flag.ContinueOnError)
	fs.SetOutput(stderr)
	in := fs.String("in", "", "path to gitleaks.toml")
	version := fs.String("version", "", "upstream tag, recorded in the output")
	out := fs.String("out", "-", "output file, or - for stdout")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *in == "" || *version == "" {
		fmt.Fprintln(stderr, "gen: -in and -version are required")
		return 2
	}
	if err := generate(*in, *version, *out, stdout); err != nil {
		fmt.Fprintln(stderr, "gen:", err)
		return 1
	}
	return 0
}

func generate(in, version, out string, stdout io.Writer) error {
	src, err := os.ReadFile(in) //nolint:gosec // The input path is the command line argument by design.
	if err != nil {
		return fmt.Errorf("read input: %w", err)
	}
	data, err := Build(src, version)
	if err != nil {
		return err
	}
	if out == "-" {
		if _, err := stdout.Write(data); err != nil {
			return fmt.Errorf("write output: %w", err)
		}
		return nil
	}
	if err := os.WriteFile(out, data, 0o644); err != nil { //nolint:gosec // Generated data is world readable by design.
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}
