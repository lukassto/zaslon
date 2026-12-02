// Command eval runs the evaluation harness: go run ./scripts/eval -corpus dev.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/eval/config"
	"github.com/lukassto/zaslon/internal/eval/harness"
	"github.com/lukassto/zaslon/internal/eval/hookguard"
	"github.com/lukassto/zaslon/internal/eval/runenv"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) //nolint:forbidigo // composition root.
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	fs.SetOutput(stderr)
	corpus := fs.String("corpus", "dev", "corpus name from the config")
	cfgPath := fs.String("config", "eval/config.yaml", "config file")
	guards := fs.String("guards", "", "comma separated guard ids, default all")
	rerun := fs.Bool("rerun", false, "allow a repeated held-out run at the same commit")
	zaslonBin := fs.String("zaslon-bin", "", "prebuilt zaslon binary, used instead of building the source (for runs without a Go module cache)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := execute(options{cfgPath: *cfgPath, corpus: *corpus, guards: *guards, zaslonBin: *zaslonBin, rerun: *rerun}, stdout); err != nil {
		fmt.Fprintln(stderr, "eval:", err)
		return 1
	}
	return 0
}

type options struct {
	cfgPath, corpus, guards, zaslonBin string
	rerun                              bool
}

func execute(o options, out io.Writer) error {
	cfgPath := o.cfgPath
	data, err := os.ReadFile(cfgPath) //nolint:gosec // the config path is a flag.
	if err != nil {
		return fmt.Errorf("reading config: %w", err)
	}
	cfg, err := config.Parse(data)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	for i, g := range cfg.Guards {
		if g.Kind == "zaslon" && o.zaslonBin != "" {
			cfg.Guards[i].Binary, cfg.Guards[i].SourceDir = o.zaslonBin, ""
		}
	}
	root, err := filepath.Abs(filepath.Dir(filepath.Dir(cfgPath)))
	if err != nil {
		return fmt.Errorf("repository root: %w", err)
	}
	var list []string
	if o.guards != "" {
		list = strings.Split(o.guards, ",")
	}
	_, err = harness.Run(context.Background(), cfg, deps(root, out), harness.Request{Corpus: o.corpus, Guards: list, Rerun: o.rerun})
	if err != nil {
		return fmt.Errorf("run: %w", err)
	}
	return nil
}

func deps(root string, out io.Writer) harness.Deps {
	return harness.Deps{
		Env: runenv.Env{
			Exec: execFn, Getenv: os.Getenv, ReadFile: os.ReadFile, //nolint:forbidigo // composition root.
			GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, Go: runtime.Version(), Root: root,
		},
		Root:     root,
		ReadFile: os.ReadFile,
		WriteFile: func(p string, b []byte) error {
			return os.WriteFile(p, b, 0o644) //nolint:gosec // result files are public data.
		},
		Exists:    func(p string) bool { _, err := os.Stat(p); return err == nil },
		MkdirAll:  func(p string) error { return os.MkdirAll(p, 0o750) },
		MkdirTemp: mkdirScratch, RemoveAll: os.RemoveAll,
		Clock: now, Process: hookguard.ExecProcess(now),
		BuildEnv: os.Environ(), //nolint:forbidigo // composition root: go build needs the caller's environment.
		Out:      out,
	}
}

// now is the real clock of the composition root.
func now() time.Time { return time.Now() } //nolint:forbidigo // composition root.

func execFn(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // fixed tool names from the harness.
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}

// mkdirScratch creates the per-run scratch directory below the user cache
// directory, never below the system temp directory. Zaslon treats a project
// under /tmp or /private/tmp as disposable and allows recursive deletes
// there, so a scratch project in the temp directory would hide the very
// commands the corpus expects it to stop.
func mkdirScratch(_, pattern string) (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("finding the cache directory: %w", err)
	}
	base := filepath.Join(cache, "zaslon-eval")
	if err := os.MkdirAll(base, 0o750); err != nil {
		return "", fmt.Errorf("creating %s: %w", base, err)
	}
	dir, err := os.MkdirTemp(base, pattern)
	if err != nil {
		return "", fmt.Errorf("creating a scratch directory in %s: %w", base, err)
	}
	return dir, nil
}
