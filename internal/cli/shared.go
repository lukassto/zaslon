package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/migrate"
	"github.com/lukassto/zaslon/internal/version"
)

// Environment variable names that are part of the protocol with the host or
// that locate the config file itself, so they cannot live in the config file.
const (
	envConfigFile    = "ZASLON_CONFIG"
	envClaudeConfig  = "CLAUDE_CONFIG_DIR"
	envProjectDir    = "CLAUDE_PROJECT_DIR"
	envNoColor       = "NO_COLOR"
	configFolder     = "zaslon"
	configFileName   = "config.yml"
	policyFileName   = "policy.yml"
	wrappersFileName = "wrappers.yml"
	trustFileName    = "trust.json"
	auditFileName    = "audit.jsonl"
	privateFileMode  = 0o600
)

// shared is the base of every command: the environment and the helpers that
// more than one command needs.
type shared struct {
	Env
}

// binaryVersion is the version of the running binary.
func (s shared) binaryVersion() string {
	if s.Version != "" {
		return s.Version
	}
	return version.Version
}

// print writes a template without parameters.
func (s shared) print(w io.Writer, key string) {
	_, _ = io.WriteString(w, s.Msg.Text(key))
}

// printf writes a template with name/value parameters and a final newline
// when the template has none.
func (s shared) printf(w io.Writer, key string, kv ...string) {
	text := s.Msg.Text(key, kv...)
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	_, _ = io.WriteString(w, text)
}

// line writes plain text that is data, such as a diff or a hash, unchanged.
func (s shared) line(w io.Writer, text string) {
	_, _ = fmt.Fprintln(w, text)
}

func (s shared) noCommand() int {
	if !s.Platform.StdoutTTY {
		s.print(s.Err, "cli.usage.main")
		return ExitUsage
	}
	return s.showBanner(true)
}

// configPath is the user config file.
func (s shared) configPath() string {
	if p := s.Getenv(envConfigFile); p != "" {
		return p
	}
	return filepath.Join(s.configRoot(), configFileName)
}

// configRoot is the directory of the user's Zaslon files (config.yml,
// policy.yml, wrappers.yml, the audit key): ZASLON_HOME when it is set, the
// zaslon folder of the platform config directory otherwise.
func (s shared) configRoot() string {
	if s.Platform.ZaslonHome != "" {
		return s.Platform.ZaslonHome
	}
	return filepath.Join(s.Platform.ConfigDir, configFolder)
}

// homeError is the refusal of a ZASLON_HOME that did not pass validation.
func (s shared) homeError() error {
	if s.Platform.ZaslonHomeErr == nil {
		return nil
	}
	return &homeRefused{msg: s.Msg, err: s.Platform.ZaslonHomeErr}
}

// resolve loads the configuration. flags maps keys to command line values.
func (s shared) resolve(flags map[string]string) (config.Resolved, error) {
	if err := s.homeError(); err != nil {
		return config.Resolved{}, err
	}
	return config.Resolve(config.Sources{FS: s.FS, Path: s.configPath(), ManagedPath: s.Platform.ManagedConfig, Getenv: s.Getenv, Flags: flags})
}

// defaults returns the embedded defaults for the rare caller that must work
// without a readable config file.
func (s shared) defaults() config.Config {
	c, _ := config.Defaults()
	return c
}

// stateDir is the state directory: the configured one or the platform default.
func (s shared) stateDir(c config.Config) (string, error) {
	if c.State.Dir != "" {
		return c.State.Dir, nil
	}
	return s.StateDir()
}

func (s shared) auditPath(c config.Config) (string, error) {
	if c.Audit.File != "" {
		return c.Audit.File, nil
	}
	dir, err := s.stateDir(c)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, auditFileName), nil
}

func (s shared) trustPath(c config.Config) (string, error) {
	dir, err := s.stateDir(c)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, trustFileName), nil
}

func (s shared) userPolicy(c config.Config) string {
	if c.Policy.UserFile != "" {
		return c.Policy.UserFile
	}
	return filepath.Join(s.configRoot(), policyFileName)
}

// wrappersFile is the user's wrapper table: shell.wrappers_file, or
// wrappers.yml next to config.yml.
func (s shared) wrappersFile(c config.Config) (path string, explicit bool) {
	if c.Shell.WrappersFile != "" {
		return c.Shell.WrappersFile, true
	}
	return filepath.Join(s.configRoot(), wrappersFileName), false
}

// wrappers reads the user's wrapper table. A missing default file means there
// is none. A file that the config names and that is missing, or one that
// cannot be read, is an error: the engine does not build and the hook asks,
// because a wrapper that is not followed hides the command behind it.
func (s shared) wrappers(c config.Config) ([]byte, error) {
	path, explicit := s.wrappersFile(c)
	raw, err := s.FS.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) && !explicit {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("wrappers file: %w", err)
	}
	return raw, nil
}

func (s shared) projectDir() string {
	if d := s.Getenv(envProjectDir); d != "" {
		return d
	}
	return s.Platform.Cwd
}

// agentVar returns the name of the first agent marker variable that is set.
// It checks the configured names and the built-in ones, so a config that was
// edited to drop a name does not switch the protection off.
func (s shared) agentVar(c config.Config) (string, bool) {
	names := append(append([]string(nil), c.Agent.EnvVars...), s.defaults().Agent.EnvVars...)
	for _, n := range names {
		if s.Getenv(n) != "" {
			return n, true
		}
	}
	return "", false
}

// refuseAgent prints the refusal and returns true when the process looks like
// an agent session. Commands that change guard files call it first, as a
// second line of defence next to the policy.
func (s shared) refuseAgent(cmd string, c config.Config) bool {
	name, ok := s.agentVar(c)
	if ok {
		s.printf(s.Err, "cli.refuse_agent", "command", cmd, "variable", name)
	}
	return ok
}

// guardConfig returns the config to use for the agent check: the resolved one,
// or the defaults when the config file is broken, so a broken file never
// disables the check.
func (s shared) guardConfig() config.Config {
	if r, err := s.resolve(nil); err == nil {
		return r.Config
	}
	return s.defaults()
}

// errText renders an error for a person. Config problems get their own
// wording per code, everything else is shown as is (and sanitised).
func (s shared) errText(err error) string {
	var ke *config.KeyError
	if errors.As(err, &ke) {
		key := "config.err." + ke.Code
		return s.Msg.Text(key, "key", ke.Key, "value", ke.Value, "want", ke.Want)
	}
	var ne *migrate.NewerError
	if errors.As(err, &ne) {
		return s.Msg.Text("cli.migrate.newer", "file", ne.File, "format", ne.Format,
			"found", itoa(ne.Found), "known", itoa(ne.Known), "binary", version.Version)
	}
	return s.Msg.Text("cli.error", "error", err.Error())
}

// errDetail renders an error as the detail of a doctor result, which has its
// own frame and so no "zaslon:" prefix.
func (s shared) errDetail(err error) string {
	var ke *config.KeyError
	var ne *migrate.NewerError
	if errors.As(err, &ke) || errors.As(err, &ne) {
		return s.errText(err)
	}
	return s.Msg.Text("cli.error_plain", "error", err.Error())
}

// fail prints an error and returns the failure exit code.
func (s shared) fail(err error) int {
	_, _ = fmt.Fprintln(s.Err, s.errText(err))
	return ExitFail
}

// newFlags creates a flag set that never prints by itself.
func (s shared) newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// parse parses args. It returns done=true with the exit code when the command
// should stop: usage on -h (exit 0) or on a bad flag (exit 2).
func (s shared) parse(fs *flag.FlagSet, args []string, usageKey string) (done bool, code int) {
	err := fs.Parse(args)
	switch {
	case err == nil:
		return false, ExitOK
	case errors.Is(err, flag.ErrHelp):
		s.print(s.Out, usageKey)
		return true, ExitOK
	}
	return true, s.usageError(usageKey, err.Error())
}

// usageError prints the problem and the usage on stderr and returns exit 2.
func (s shared) usageError(usageKey, problem string) int {
	if problem != "" {
		s.printf(s.Err, "cli.error", "error", problem)
	}
	s.print(s.Err, usageKey)
	return ExitUsage
}

func itoa(n int) string { return strconv.Itoa(n) }
