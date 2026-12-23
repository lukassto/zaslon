package cli

import (
	"context"
	"io"
	"io/fs"
	"time"

	"github.com/lukassto/zaslon/internal/presence"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/audit/anchor"
	"github.com/lukassto/zaslon/internal/blast"
	"github.com/lukassto/zaslon/internal/canary"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/notify"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/settings"
	"github.com/lukassto/zaslon/internal/update"
)

// Exit codes shared by the commands.
const (
	ExitOK    = 0
	ExitFail  = 1
	ExitUsage = 2
)

// FileSystem is the file access of the commands.
type FileSystem interface {
	config.FS
	ReadDir(name string) ([]fs.DirEntry, error)
}

// Fetcher gets a small document over HTTPS. It is an interface so that no
// network package is imported below cmd (the hot path has no network code),
// and tests need no server. Only `zaslon doctor` ever calls it.
type Fetcher interface {
	// Get returns at most maxBytes of the body of url, or an error for any
	// status other than 200.
	Get(ctx context.Context, url string, maxBytes int64) ([]byte, error)
}

// Platform is what the commands need to know about the machine and process.
type Platform struct {
	GOOS string
	// Home is the user's home directory.
	Home string
	// ConfigDir is the user config directory (XDG_CONFIG_HOME or the platform
	// equivalent), the config file lives in its "zaslon" folder.
	ConfigDir string
	// ZaslonHome is the validated ZASLON_HOME, empty when the variable is
	// unset or invalid. Config, state, audit log and policy defaults live
	// below it, see [zhome].
	ZaslonHome string
	// ZaslonHomeErr is why a set ZASLON_HOME was refused. While it is set,
	// every command fails and the hook answers ask, so an isolated Zaslon
	// never falls back to the default locations.
	ZaslonHomeErr error
	// Cwd is the working directory.
	Cwd string
	// Binary is the absolute path of the running zaslon binary.
	Binary string
	// StdinTTY and StdoutTTY say whether the standard streams are terminals.
	StdinTTY, StdoutTTY bool
	// StdinKind says what standard input is: "tty", "null" for the null
	// device or a closed stream, "pipe", "file" or "unknown". An approval
	// client that confirmed with a person starts `learn --apply` with a null
	// stdin, and a pipe is what a hook is fed through.
	StdinKind string
	// ManagedConfig is the managed Zaslon config file of this machine, empty
	// for a platform without a managed directory. The composition root fills
	// it, and tests point it into a temporary directory.
	ManagedConfig string
	// Root says the process runs as the superuser, which makes the policy
	// stricter about the home directory /root. Doctor warns about it.
	Root bool
}

// EngineInput is what the policy engine factory needs. The factory lives in
// the composition root, so this package stays testable with a fake judge and
// the engine can be swapped without touching any command.
type EngineInput struct {
	Config config.Config
	Home   string
	// UserPolicy and ProjectPolicy are absolute policy file paths.
	UserPolicy, ProjectPolicy string
	// Lookup finds the other policy files: user directories and the project
	// policy of the project and its parent directories. A zero value means
	// only UserPolicy and ProjectPolicy.
	Lookup policy.Lookup
	// Trust says which policy files a person pinned.
	Trust policy.TrustStore
	// ProtectedPaths are guard files the agent must not write.
	ProtectedPaths []string
	// CheckExamples runs the examples of the built-in rules while loading,
	// which `zaslon doctor` wants and the hook skips for speed.
	CheckExamples bool
	// Canary is the decoy registry of this call. Nil means no registry.
	Canary policy.CanaryChecker
	// Grants is the person's scoped grants for the rules that allow them. Nil means none.
	Grants policy.GrantChecker
	// FS replaces the real file system of the engine. Nil means the real one.
	// `zaslon try` passes an empty in-memory one so its verdicts do not depend
	// on the machine.
	FS policy.FileSystem
	// Timing is called at the end of each start-up phase. Nil means no timing.
	Timing func(phase string)
	// Bundle is the installed rules bundle, nil when there is none or it did
	// not load. It sits between the built-in rules and the user policy.
	Bundle *policy.Bundle
	// Notes are lines for every verdict, for example why the bundle was not used.
	Notes []string
	// Wrappers is the user's table of extra command wrappers, in the format of
	// [shell.Options]. Nil means none.
	Wrappers []byte
	// BundleFallback is the note the factory adds when it had to drop Bundle
	// because the rules did not build with it.
	BundleFallback string
}

// UpdateWire replaces the real network, the GitHub CLI and the update settings
// of `zaslon rules update`, so tests run against a fake release server. The
// zero value means the real ones. The composition root never sets it.
type UpdateWire struct {
	HTTP   update.HTTPClient
	Runner update.Runner
	Finder update.PathFinder
	// Tune changes the update config, for example the allowed hosts.
	Tune func(*update.Config)
}

// PolicyFileLister reports every policy file of an engine input, also the ones
// that fail to load.
type PolicyFileLister func(EngineInput) ([]policy.FileInfo, error)

// FileFactLister reads every file fact that the policy files and the engine
// config declare, for `zaslon doctor`. home and project say where ~ and
// {project} lead.
type FileFactLister func(in EngineInput, home, project string) ([]policy.FileFactStatus, error)

// EngineFactory builds the policy engine.
type EngineFactory func(EngineInput) (app.Judge, error)

// Env is everything the commands take from the outside world.
type Env struct {
	In       io.Reader
	Out, Err io.Writer
	Getenv   func(string) string
	Now      func() time.Time
	Sleep    func(time.Duration)
	FS       FileSystem
	// SettingsFS is the file access to the host settings: doctor reads them,
	// init and uninstall write them.
	SettingsFS settings.FileSystem
	Runner     doctor.Runner
	// Detach starts the notify command in the background for a redaction. Nil
	// turns those notices off.
	Detach Detacher
	// HookRunner starts the registered hook for the self test of doctor. Nil
	// leaves the self test out.
	HookRunner doctor.CommandRunner
	// TempDir creates a private temporary directory for the self test.
	TempDir func(pattern string) (dir string, cleanup func(), err error)
	// LookPath finds a program on the PATH without running it. Nil skips the
	// check of the sandbox prerequisites.
	LookPath func(name string) (string, error)
	Fetcher  Fetcher
	// EvalLinks resolves the symbolic links of a path, like
	// filepath.EvalSymlinks. `zaslon allow --dir` stores the directory with and
	// without links resolved. Nil means the path is taken as written.
	EvalLinks func(path string) (string, error)
	Platform  Platform
	// StateDir returns the platform default state directory.
	StateDir func() (string, error)
	// HookStateDir is StateDir without the overrides from ZASLON_* variables,
	// which the hook must not obey. Nil means StateDir.
	HookStateDir func() (string, error)
	Engine       EngineFactory
	// Rules runs the examples of rule packs for `zaslon test --rules`.
	Rules RuleChecker
	// PolicyFiles lists the policy files the engine looks at, for
	// `zaslon doctor`. Nil leaves that check out.
	PolicyFiles PolicyFileLister
	// FileFacts reads the declared file facts, for `zaslon doctor`. Nil leaves
	// that check out.
	FileFacts FileFactLister
	// Canary is the outside world of the decoy registry: its file system, clock
	// and random source. A zero value (no file system) turns decoys off.
	Canary canary.Deps
	// Exec starts external programs for audit anchors: the key store tools and
	// the user defined anchor command. Nil turns both off.
	Exec anchor.Runner
	// BlastFS and BlastGit are the outside world of the blast radius line. A
	// nil BlastFS turns the line off.
	BlastFS  blast.FS
	BlastGit blast.Git
	// WrittenFS is the file system of taint.own_written_files. Nil keeps that
	// setting off, whatever the config says.
	WrittenFS app.WrittenFS
	// Update is the test seam of the rules update, see [UpdateWire].
	Update UpdateWire
	// UI starts and removes the dashboard binary. Nil turns `zaslon ui` off.
	UI UIHost
	// Notify is the world of the remote notifications.
	Notify NotifyWorld
	// ParentCommand returns the command line of the parent process, or "" when
	// it cannot be found. It is a function because looking it up starts a
	// program, which only `learn --apply --ui-confirmed` needs.
	ParentCommand func() string
	// Tty opens the controlling terminal for a question that stdin must not
	// answer. It is nil or fails where no terminal exists.
	Tty func() (io.ReadCloser, error)
	// Presence builds the providers of a proof of human presence from the
	// configuration. Nil means none, which refuses every command that needs the
	// proof: the strict side.
	Presence func(presence.Config) presence.Chain
	// TTYBinding names the controlling terminal with its session, user and
	// boot, or returns "" without a terminal. A grace window of a command typed
	// on a terminal is bound to it. Nil means no window.
	TTYBinding func() string
	// GraceToken reads the grace token of an approval client from an inherited
	// descriptor. Nil means a client cannot use a window.
	GraceToken func(fd int) (string, error)
	// TtySecret shows the prompt on the controlling terminal and reads one
	// line from it without echo. It is nil or fails where no terminal exists.
	TtySecret func(prompt string) (string, error)
	// OpenURL hands an https URL to the person's browser. It is nil where no
	// browser can be started.
	OpenURL func(url string) error
	// Skills holds the agent skills shipped with the binary, one folder per
	// skill. `zaslon init --skill` copies one into the host's skills folder.
	Skills fs.FS
	// Version is the version of the running binary for the rules commands. Empty
	// means [version.Version]; tests set it so they need no global.
	Version string
	Msg     messages.Messages
}

// NotifyWorld is the outside world of the remote notifications. The zero value
// turns them off: the hook queues nothing and the notify command says so.
type NotifyWorld struct {
	// FS reads notify.yml and the credential files and holds the outbox.
	FS notify.FS
	// Transport sends the HTTP requests of the channels. It is the one place
	// that touches the network, built in the composition root.
	Transport notify.Transport
	// Rand makes the ids of events.
	Rand io.Reader
}

// Command is one CLI command.
type Command interface {
	// Run executes the command with the arguments after its name and returns
	// the process exit code.
	Run(ctx context.Context, args []string) int
}
