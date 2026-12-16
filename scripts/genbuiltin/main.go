// Command genbuiltin compiles the built-in YAML data into Go literals:
//
//	go run -tags zaslon_bootstrap ./scripts/genbuiltin          # write
//	go run -tags zaslon_bootstrap ./scripts/genbuiltin -check   # fail on drift
//
// The rule packs, the shared lists, the access data, the engine defaults, the
// MCP catalog, defaults and limits, the message catalog and the notification
// defaults stay YAML for people to read and review. The hook
// process runs on the generated tables, so it does not parse YAML. The
// bootstrap tag keeps the generator buildable when the generated files do not
// match the types any more.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) //nolint:forbidigo // composition root.
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("genbuiltin", flag.ContinueOnError)
	fs.SetOutput(stderr)
	check := fs.Bool("check", false, "fail when the generated files differ from the YAML sources")
	root := fs.String("root", ".", "repository root")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	files, err := render()
	if err != nil {
		fmt.Fprintln(stderr, "genbuiltin:", err)
		return 1
	}
	if *check {
		if drift := diff(*root, files); len(drift) > 0 {
			fmt.Fprintln(stderr, "genbuiltin: generated files are stale, run `make generate`:")
			for _, d := range drift {
				fmt.Fprintln(stderr, "  "+d)
			}
			return 1
		}
		fmt.Fprintf(stdout, "genbuiltin: %d generated files are current\n", len(files))
		return 0
	}
	if err := writeFiles(*root, files); err != nil {
		fmt.Fprintln(stderr, "genbuiltin:", err)
		return 1
	}
	return 0
}

// generatedGlobs are the files this command owns, so a stale one is removed.
func generatedGlobs() []string {
	return []string{"internal/policy/generated_*.go", "internal/messages/generated_*.go", "internal/mcp/generated_*.go", "internal/mcphost/generated_*.go", "internal/notify/generated_*.go", "docs/reference/schema/*.schema.json"}
}

func diff(root string, files map[string][]byte) []string {
	var out []string
	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(root, name)) //nolint:gosec // a path of this repository.
		if err != nil || string(got) != string(want) {
			out = append(out, name)
		}
	}
	for _, name := range existing(root) {
		if _, ok := files[name]; !ok {
			out = append(out, name+" (no longer generated)")
		}
	}
	sort.Strings(out)
	return out
}

func existing(root string) []string {
	var out []string
	for _, g := range generatedGlobs() {
		m, _ := filepath.Glob(filepath.Join(root, g))
		for _, p := range m {
			rel, err := filepath.Rel(root, p)
			if err == nil {
				out = append(out, filepath.ToSlash(rel))
			}
		}
	}
	return out
}

func writeFiles(root string, files map[string][]byte) error {
	for _, name := range existing(root) {
		if _, ok := files[name]; !ok {
			if err := os.Remove(filepath.Join(root, name)); err != nil {
				return fmt.Errorf("remove %s: %w", name, err)
			}
		}
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(root, name), data, 0o644); err != nil { //nolint:gosec // source files.
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	return nil
}

func goName(s string) string {
	var b strings.Builder
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '-' || r == '.' }) {
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	return b.String()
}
