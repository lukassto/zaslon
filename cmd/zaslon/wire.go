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
	"github.com/lukassto/zaslon/internal/presence"
	"github.com/lukassto/zaslon/internal/settings"
	"github.com/lukassto/zaslon/internal/shell"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/zhome"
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
	plat := platform(managedDir)
	homeState := ""
	if plat.ZaslonHome != "" {
		homeState = zhome.StateDir(plat.ZaslonHome)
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
		EvalLinks:  osfs.FS{}.EvalSymlinks,
		BlastFS:    osfs.FS{},
		WrittenFS:  osfs.FS{},
		BlastGit:   hostGit{osfs.Git{Env: os.Environ()}},
		HookRunner: doctor.ExecCommandRunner{},
		LookPath:   exec.LookPath,
		TempDir:    makeTempDir,
		Runner:     doctor.ExecRunner{},
		Fetcher:    newFetcher(newHTTPClient()),
		Notify:     cli.NotifyWorld{FS: osfs.FS{}, Transport: newNotifyTransport(), Rand: rand.Reader},
		Platform:   plat,
		StateDir:   func() (string, error) { return taint.DefaultDirUnder(os.Getenv, homeState) },
		// The repository's settings can put ZASLON_STATE_DIR into the hook's environment.
		HookStateDir:  func() (string, error) { return taint.DefaultDirUnder(withoutZaslon(os.Getenv), homeState) },
		Engine:        newEngine,
		Rules:         checkRules,
		PolicyFiles:   inspectPolicyFiles,
		FileFacts:     inspectFileFacts,
		Canary:        canary.Deps{FS: osdisk.Disk{}, Now: time.Now, Rand: rand.Reader},
		Exec:          execRunner{},
		Detach:        detachRunner{},
		ParentCommand: parentCommand,
		Tty:           openTTY,
		TtySecret:     readTTYSecret,
		TTYBinding:    ttyBinding,
		GraceToken:    readGraceToken,
		Presence:      func(c presence.Config) presence.Chain { return presenceChain(c) },
		OpenURL:       openBrowser,
		UI:            uiHost{},
		Skills:        skills.FS,
		Msg:           msg,
	}, nil
}

// platform collects what the process knows about its machine. A value that
// cannot be found stays empty, and the commands that need it say so.
func platform(managedDir string) cli.Platform {
	p := cli.Platform{GOOS: runtime.GOOS, StdinTTY: isTerminal(os.Stdin), StdoutTTY: isTerminal(os.Stdout)}
	p.StdinKind = stdinKind(os.Stdin)
	p.Root = os.Geteuid() == 0
	p.ManagedConfig = settings.ManagedConfigFile(p.GOOS)
	if managedDir != "" {
		p.ManagedConfig = filepath.Join(managedDir, settings.MustDefaults().Files.ZaslonManaged)
	}
	// ZASLON_HOME comes from the process environment only. The hook cannot tell
	// the env block of a settings file from the command that started it, which
	// is why doctor fails when a settings file sets it.
	p.ZaslonHome, p.ZaslonHomeErr = zhome.Resolve(os.Getenv, zhome.OS{}, os.Geteuid())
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

// stdinKind tells apart a terminal, the null device, a pipe and a file. A
// stream that cannot be looked at is "unknown", which no caller trusts.
func stdinKind(f *os.File) string {
	fi, err := f.Stat()
	if err != nil {
		return "unknown"
	}
	switch m := fi.Mode(); {
	case m&os.ModeCharDevice != 0:
		if null, nerr := os.Stat(os.DevNull); nerr == nil && os.SameFile(fi, null) {
			return "null"
		}
		return "tty"
	case m&(os.ModeNamedPipe|os.ModeSocket) != 0:
		return "pipe"
	case m.IsRegular():
		return "file"
	}
	return "unknown"
}

// parentCommand returns the command line of the parent process through ps.
// It returns "" where ps is missing or fails.
func parentCommand() string {
	out, err := exec.CommandContext(context.Background(), "ps", "-o", "command=", "-p", fmt.Sprint(os.Getppid())).Output() //nolint:gosec // G204: a fixed tool, the argument is our own parent process id
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// engineOptions maps the engine input to the options of the policy engine. The
// preset is data (internal/config/presets), so no preset name appears here.
func engineOptions(in cli.EngineInput) (policy.Options, error) {
	overlay, err := config.PresetOverlay(in.Config.Preset)
	if err != nil {
		return policy.Options{}, fmt.Errorf("preset: %w", err)
	}
	var fsys policy.FileSystem = policy.OSFS{}
	if in.FS != nil {
		fsys = in.FS
	}
	var sh *shell.Analyzer
	if in.Wrappers != nil {
		// A table that does not load is an error: every call asks and doctor
		// reports it, because a wrapper that is not followed hides its command.
		var err error
		if sh, err = shell.New(shell.Options{Wrappers: in.Wrappers}); err != nil {
			return policy.Options{}, fmt.Errorf("shell wrappers: %w", err)
		}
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
		Lookup:               absLookup(in.Lookup),
		ConfigOverlay:        overlay,
		ProtectedPaths:       in.ProtectedPaths,
		Home:                 in.Home,
		CheckBuiltinExamples: in.CheckExamples,
		Canary:               in.Canary,
		Grants:               in.Grants,
		Context:              realProbes(),
		Timing:               in.Timing,
	}
	if sh != nil {
		opts.Shell = sh // not assigned when nil: a nil pointer in the interface is not nil
	}
	return opts, nil
}

// newEngine builds the policy engine from the resolved settings.
func newEngine(in cli.EngineInput) (app.Judge, error) {
	opts, err := engineOptions(in)
	if err != nil {
		return nil, err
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

// inspectPolicyFiles lists the policy files of the engine input with their
// authority and pin state, for `zaslon doctor`.
func inspectPolicyFiles(in cli.EngineInput) ([]policy.FileInfo, error) {
	opts, err := engineOptions(in)
	if err != nil {
		return nil, err
	}
	files, err := policy.InspectPolicyFiles(opts)
	if err != nil {
		return nil, fmt.Errorf("policy: %w", err)
	}
	return files, nil
}

// inspectFileFacts reads the file facts of the engine input the way the hook
// would, for `zaslon doctor`.
func inspectFileFacts(in cli.EngineInput, home, project string) ([]policy.FileFactStatus, error) {
	opts, err := engineOptions(in)
	if err != nil {
		return nil, err
	}
	facts, err := policy.InspectFileFacts(opts, home, project)
	if err != nil {
		return nil, fmt.Errorf("policy: %w", err)
	}
	return facts, nil
}

// checkRules runs the examples of rule packs for `zaslon test --rules`, with
// the same preset as the engine. Examples run in a synthetic environment, so
// they do not depend on this machine.
func checkRules(in cli.RuleCheckInput) ([]policy.RuleReport, error) {
	overlay, err := config.PresetOverlay(in.Config.Preset)
	if err != nil {
		return nil, fmt.Errorf("preset: %w", err)
	}
	opts := policy.Options{Getenv: os.Getenv, Now: time.Now, ConfigOverlay: overlay}
	if in.Wrappers != nil {
		sh, err := shell.New(shell.Options{Wrappers: in.Wrappers})
		if err != nil {
			return nil, fmt.Errorf("shell wrappers: %w", err)
		}
		opts.Shell = sh
	}
	reports, err := policy.CheckRules(opts, in.Sources)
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

// absLookup drops a project directory or ceiling that is not an absolute path,
// like absOrEmpty does for the single policy files: a relative path would mean
// a different file for every working directory. The policy engine itself
// refuses a relative policy directory.
func absLookup(lk policy.Lookup) policy.Lookup {
	if !filepath.IsAbs(lk.ProjectDir) {
		lk.ProjectDir, lk.Ceiling = "", ""
	}
	if lk.Ceiling != "" && !filepath.IsAbs(lk.Ceiling) {
		lk.Ceiling = ""
	}
	return lk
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
