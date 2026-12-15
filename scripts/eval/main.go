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
	o := options{}
	fs.StringVar(&o.corpus, "corpus", "dev", "corpus name from the config")
	fs.StringVar(&o.cfgPath, "config", "eval/config.yaml", "config file")
	fs.StringVar(&o.guards, "guards", "", "comma separated guard ids or profile keys (id@profile, e.g. zaslon@configured), default all")
	fs.BoolVar(&o.rerun, "rerun", false, "label the result of a held-out corpus as development data (not allowed for a sealed corpus)")
	fs.StringVar(&o.zaslonBin, "zaslon-bin", "", "prebuilt zaslon binary, used instead of building the source (for runs without a Go module cache)")
	fs.BoolVar(&o.initLedger, "init-ledger", false, "create the run ledger on this machine and import the old counter")
	fs.StringVar(&o.seal, "seal", "", "append the sealed entry of this corpus to the ledger")
	fs.IntVar(&o.rounds, "rounds", 0, "with -seal: validation rounds")
	fs.StringVar(&o.defects, "defects", "", "with -seal: defect counts per kind, kind=n,kind=n")
	fs.StringVar(&o.notes, "notes", "", "with -seal: free text for the entry")
	fs.StringVar(&o.freeze, "freeze", "", "append the freeze entry of this sealed corpus to the ledger")
	fs.StringVar(&o.validate, "validate", "", "validate a draft held-out corpus file and print case ids and defect kinds")
	fs.StringVar(&o.protocol, "protocol", "", "with -validate: protocol table name from the config, for the count check")
	fs.StringVar(&o.companion, "companion", "", "with -validate: the unscored companion file, checked against the companion protocol and for duplicates across both files")
	fs.StringVar(&o.hostProfile, "host-profile", "", "with -validate: host profile file, for the rules about configured servers")
	fs.StringVar(&o.validateProfile, "validate-profile", "", "validate a host profile file")
	fs.StringVar(&o.withCorpus, "with-corpus", "", "with -validate-profile: held-out corpus file whose case paths are compared with the project of each local server")
	fs.BoolVar(&o.ownManagedDir, "own-managed-dir", false, "the managed settings directory of this platform belongs to the run (scripts/eval-docker.sh provides it in the container); a host profile with managed servers needs it")
	fs.BoolVar(&o.printManagedDir, "print-managed-dir", false, "print the managed settings directory of this platform and exit")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	return dispatch(o, stdout, stderr)
}

type options struct {
	cfgPath, corpus, guards, zaslonBin string
	rerun, initLedger                  bool
	seal, defects, notes, freeze       string
	rounds                             int
	validate, protocol                 string
	companion, hostProfile             string
	validateProfile, withCorpus        string
	ownManagedDir, printManagedDir     bool
}

func dispatch(o options, stdout, stderr io.Writer) int {
	var code int
	var err error
	switch {
	case o.printManagedDir:
		fmt.Fprintln(stdout, newProfilePlacer(runtime.GOOS, false).managedDir)
	case o.validateProfile != "":
		code, err = validateProfileFile(o, stdout)
	case o.validate != "":
		code, err = validateCorpus(o, stdout)
	case o.initLedger:
		err = execInitLedger(o, stdout)
	case o.seal != "":
		err = execSeal(o, stdout)
	case o.freeze != "":
		err = execFreeze(o, stdout)
	default:
		err = execute(o, stdout)
	}
	if err != nil {
		fmt.Fprintln(stderr, "eval:", err)
		return 1
	}
	return code
}

func loadConfig(path string) (config.Config, string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the config path is a flag.
	if err != nil {
		return config.Config{}, "", fmt.Errorf("reading config: %w", err)
	}
	cfg, err := config.Parse(data)
	if err != nil {
		return config.Config{}, "", fmt.Errorf("config: %w", err)
	}
	root, err := filepath.Abs(filepath.Dir(filepath.Dir(path)))
	if err != nil {
		return config.Config{}, "", fmt.Errorf("repository root: %w", err)
	}
	return cfg, root, nil
}

func execute(o options, out io.Writer) error {
	cfg, root, err := loadConfig(o.cfgPath)
	if err != nil {
		return err
	}
	for i, g := range cfg.Guards {
		if g.Kind == "zaslon" && o.zaslonBin != "" {
			cfg.Guards[i].Binary, cfg.Guards[i].SourceDir = o.zaslonBin, ""
		}
	}
	var list []string
	if o.guards != "" {
		list = strings.Split(o.guards, ",")
	}
	placer := newProfilePlacer(runtime.GOOS, o.ownManagedDir)
	placer.report = out
	_, err = harness.Run(context.Background(), cfg, deps(root, out, placer), harness.Request{Corpus: o.corpus, Guards: list, Rerun: o.rerun})
	if err != nil {
		return fmt.Errorf("run: %w", err)
	}
	return nil
}

func deps(root string, out io.Writer, profiles harness.Placer) harness.Deps {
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
		AppendFile: appendFile,
		Profiles:   profiles,
		Home:       home(),
		Exists:     func(p string) bool { _, err := os.Stat(p); return err == nil },
		MkdirAll:   func(p string) error { return os.MkdirAll(p, 0o750) },
		MkdirTemp:  mkdirScratch, RemoveAll: os.RemoveAll,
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

// appendFile adds to a file and creates it with its directory. The ledger is
// private to the maintainer, so it is not world readable.
func appendFile(p string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(p), err)
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // the ledger path comes from the config.
	if err != nil {
		return fmt.Errorf("opening %s: %w", p, err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return fmt.Errorf("writing %s: %w", p, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("closing %s: %w", p, err)
	}
	return nil
}

func home() string {
	h, err := os.UserHomeDir() //nolint:forbidigo // composition root.
	if err != nil {
		return ""
	}
	return h
}
