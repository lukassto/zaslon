package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/canary"
	"github.com/lukassto/zaslon/internal/canary/osdisk"
	"github.com/lukassto/zaslon/internal/cli"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/osfs"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/settings"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/skills"
)

// buildEnv connects the CLI to the real world.
//
// managedDir replaces the managed settings directory, which only tests do: the
// agent must not be able to move it, so no environment variable can.
func buildEnv(managedDir string) (cli.Env, error) {
	msg, err := messages.Default()
	if err != nil {
		return cli.Env{}, fmt.Errorf("message catalog: %w", err)
	}
	return cli.Env{
		In:         os.Stdin,
		Out:        os.Stdout,
		Err:        os.Stderr,
		Getenv:     os.Getenv,
		Now:        time.Now,
		Sleep:      time.Sleep,
		FS:         osfs.FS{},
		SettingsFS: osfs.FS{},
		BlastFS:    osfs.FS{},
		BlastGit:   hostGit{osfs.Git{Env: os.Environ()}},
		HookRunner: doctor.ExecCommandRunner{},
		LookPath:   exec.LookPath,
		TempDir:    makeTempDir,
		Runner:     doctor.ExecRunner{},
		Fetcher:    newFetcher(newHTTPClient()),
		Platform:   platform(managedDir),
		StateDir:   func() (string, error) { return taint.DefaultDir(os.Getenv) },
		// The repository's settings can put ZASLON_STATE_DIR into the hook's environment.
		HookStateDir: func() (string, error) { return taint.DefaultDir(withoutZaslon(os.Getenv)) },
		Engine:       newEngine,
		Rules:        checkRules,
		Canary:       canary.Deps{FS: osdisk.Disk{}, Now: time.Now, Rand: rand.Reader},
		Exec:         execRunner{},
		Tty:          openTTY,
		TtySecret:    readTTYSecret,
		OpenURL:      openBrowser,
		Skills:       skills.FS,
		Msg:          msg,
	}, nil
}

// platform collects what the process knows about its machine. A value that
// cannot be found stays empty, and the commands that need it say so.
func platform(managedDir string) cli.Platform {
	p := cli.Platform{GOOS: runtime.GOOS, StdinTTY: isTerminal(os.Stdin), StdoutTTY: isTerminal(os.Stdout)}
	p.Root = os.Geteuid() == 0
	p.ManagedConfig = settings.ManagedConfigFile(p.GOOS)
	if managedDir != "" {
		p.ManagedConfig = filepath.Join(managedDir, settings.MustDefaults().Files.ZaslonManaged)
	}
	p.Home, _ = os.UserHomeDir()
	p.ConfigDir, _ = os.UserConfigDir()
	p.Cwd, _ = os.Getwd()
	if exe, err := os.Executable(); err == nil {
		p.Binary = exe
	}
	return p
}

// makeTempDir creates a private directory for the doctor self test and the
// function that removes it again.
func makeTempDir(pattern string) (string, func(), error) {
	dir, err := os.MkdirTemp("", pattern)
	if err != nil {
		return "", nil, fmt.Errorf("temporary directory: %w", err)
	}
	return dir, func() { _ = os.RemoveAll(dir) }, nil
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// newEngine builds the policy engine from the resolved settings. The preset
// is data (internal/config/presets), so no preset name appears here.
func newEngine(in cli.EngineInput) (app.Judge, error) {
	overlay, err := config.PresetOverlay(in.Config.Preset)
	if err != nil {
		return nil, fmt.Errorf("preset: %w", err)
	}
	var fsys policy.FileSystem = policy.OSFS{}
	if in.FS != nil {
		fsys = in.FS
	}
	opts := policy.Options{
		Bundle:               in.Bundle,
		Notes:                in.Notes,
		FS:                   fsys,
		Getenv:               os.Getenv,
		Now:                  time.Now,
		Trust:                in.Trust,
		UserPolicy:           absOrEmpty(in.UserPolicy),
		ProjectPolicy:        absOrEmpty(in.ProjectPolicy),
		ConfigOverlay:        overlay,
		ProtectedPaths:       in.ProtectedPaths,
		CheckBuiltinExamples: in.CheckExamples,
		Canary:               in.Canary,
		Context:              realProbes(),
		Timing:               in.Timing,
	}
	eng, err := policy.New(opts)
	if err != nil && in.Bundle != nil {
		// The installed rules do not build here. The built-in rules take over and
		// every verdict says so, so a damaged bundle never leaves the guard blind.
		opts.Bundle, opts.Notes = nil, append(append([]string(nil), in.Notes...), in.BundleFallback)
		eng, err = policy.New(opts)
	}
	if err != nil {
		return nil, fmt.Errorf("policy: %w", err)
	}
	if eng == nil {
		return nil, errors.New("policy: no engine")
	}
	return eng, nil
}

// checkRules runs the examples of rule packs for `zaslon test --rules`, with
// the same preset as the engine. Examples run in a synthetic environment, so
// they do not depend on this machine.
func checkRules(in cli.RuleCheckInput) ([]policy.RuleReport, error) {
	overlay, err := config.PresetOverlay(in.Config.Preset)
	if err != nil {
		return nil, fmt.Errorf("preset: %w", err)
	}
	reports, err := policy.CheckRules(policy.Options{Getenv: os.Getenv, Now: time.Now, ConfigOverlay: overlay}, in.Sources)
	if err != nil {
		return nil, fmt.Errorf("policy: %w", err)
	}
	return reports, nil
}

// absOrEmpty drops a path that is not absolute: the engine wants absolute
// policy paths, and a relative one would depend on the working directory.
func absOrEmpty(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return ""
}

// withoutZaslon hides every ZASLON_* variable from getenv.
func withoutZaslon(getenv func(string) string) func(string) string {
	return func(k string) string {
		if strings.HasPrefix(strings.ToUpper(k), "ZASLON_") {
			return ""
		}
		return getenv(k)
	}
}

// openBrowser hands an https URL to the system's default browser. It starts a
// local program and makes no network call itself.
func openBrowser(link string) error {
	if !strings.HasPrefix(link, "https://") {
		return fmt.Errorf("refusing to open %q: not an https URL", link)
	}
	name, args := "xdg-open", []string{link}
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", link}
	}
	cmd := exec.CommandContext(context.Background(), name, args...) //nolint:gosec // G204: the program is one of three fixed names and the link is checked to be https
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("open browser: %w", err)
	}
	return nil
}
