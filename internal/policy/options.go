package policy

import (
	"time"

	"github.com/lukassto/zaslon/internal/ctxfacts"
	"github.com/lukassto/zaslon/internal/shell"
)

// FileSystem is the part of the file system the engine needs. It is defined
// here, where it is consumed, so tests inject a fake and the wiring layer
// passes [OSFS].
type FileSystem interface {
	// EvalSymlinks resolves symbolic links like filepath.EvalSymlinks.
	EvalSymlinks(path string) (string, error)
	// ReadFile reads a whole file, used for policy files.
	ReadFile(path string) ([]byte, error)
	// ReadDir lists the names of the files in a directory, without
	// subdirectories. A link to a file counts as a file.
	ReadDir(path string) ([]string, error)
	// CaseInsensitive reports whether file names compare without case, as on
	// macOS and Windows. Guard paths are compared lower-cased then.
	CaseInsensitive() bool
}

// ShellAnalyzer turns a shell line into a structured analysis. It is defined
// here, where it is consumed; *shell.Analyzer implements it.
type ShellAnalyzer interface {
	Analyze(src string) shell.Analysis
}

// TrustStore says which policy files a person has pinned.
type TrustStore interface {
	// PinnedAt reports whether a person pinned the file at path with the given
	// lower-case hex SHA-256. A pin of the same content at another path does
	// not count.
	PinnedAt(path, sha256Hex string) bool
	// Pinned reports whether any file was pinned with the hash, whatever its
	// path. Pins of earlier versions were made this way, so the project policy
	// of the project directory still honours them, see [Lookup].
	Pinned(sha256Hex string) bool
}

// HashSet is a [TrustStore] backed by a set of lower-case hex SHA-256 values.
// It ignores the path, which suits tests and library users with one file.
type HashSet map[string]struct{}

// Pinned reports whether the hash is in the set.
func (h HashSet) Pinned(sha256Hex string) bool {
	_, ok := h[sha256Hex]
	return ok
}

// PinnedAt implements [TrustStore].
func (h HashSet) PinnedAt(_, sha256Hex string) bool { return h.Pinned(sha256Hex) }

// GrantChecker says whether an owner grant lets a write pass a rule, see
// internal/grant. It is defined here, where it is consumed.
type GrantChecker interface {
	// Covers reports whether an active grant covers a write to a path for the
	// rule. forms are the spellings of the path that the guard checks: as
	// written and with links resolved. Every one of them must be covered. An
	// implementation that cannot tell answers false.
	Covers(rule string, forms []string, fold bool) bool
}

// Options configures [New]. Every field is optional.
type Options struct {
	// FS is the file system. Nil means [OSFS].
	FS FileSystem
	// Getenv looks up an environment variable. Nil means every variable is unset.
	Getenv func(string) string
	// Now is the clock used for the expiry of user allow rules. Nil means no
	// clock: a rule with an expiry then never applies.
	Now func() time.Time
	// Trust holds the pins of the project policy files. Nil pins nothing.
	Trust TrustStore
	// UserPolicy and ProjectPolicy are absolute policy file paths, read through
	// FS. A missing file is not an error. Empty means no such layer.
	UserPolicy, ProjectPolicy string
	// Lookup finds more policy files: user directories, and the project policy
	// of the project directory and of the directories above it. A project
	// directory in it replaces ProjectPolicy.
	Lookup Lookup
	// Home is the user's home directory. The engine writes the paths it guards
	// below it as "~/..." and stops the guard of their parent directories there.
	// Empty means a path below home is guarded as an absolute path.
	Home string
	// ConfigOverlay is an optional YAML document that overrides fields of the
	// embedded defaults. Unknown keys are an error.
	ConfigOverlay []byte
	// ProtectedPaths adds files that agents must not write, for example the
	// exact config path of this install, or a directory as "dir/**". The engine
	// guards each entry and the directories above it, see guardGlobs; an entry
	// with another pattern is a guard glob as in the packs.
	ProtectedPaths []string
	// CheckBuiltinExamples runs the match and not_match examples of the
	// built-in rules during New. User and project rules are always checked.
	// Tests and `zaslon doctor` turn this on, the hook leaves it off for speed.
	CheckBuiltinExamples bool
	// Credentials is the credential catalogue. Nil builds one from
	// internal/secrets, which loads embedded data: the composition root builds it
	// once and passes it in.
	Credentials Credentials
	// Shell is the shell analyzer. Nil means a new one is built with default
	// options, which loads embedded data: the composition root builds it once and
	// passes it in.
	Shell ShellAnalyzer
	// Canary is the decoy registry, loaded once for the call by the app layer.
	// Nil means no registry: the canary rules then never fire.
	Canary CanaryChecker
	// Context answers the context facts that rules ask for, see
	// [ctxfacts.Provider]. Nil leaves context rules inactive: they never
	// escalate or relax, which is the behaviour of library use and of tests
	// that do not care about the machine.
	Context ctxfacts.Provider
	// Grants lets a person's scoped grant relax the path rules that the grant
	// configuration lists, for a write to a path the grant covers. Nil means no
	// grants. A session that saw untrusted content never uses them.
	Grants GrantChecker
	// Registry replaces the default rule kinds. Tests use it; nil means the defaults.
	Registry Registry

	// Bundle is the installed rules bundle. Its packs replace the built-in
	// packs of the same name, below the user and project policy, see
	// [Bundle]. Nil means the built-in rules only.
	Bundle *Bundle
	// Notes are extra lines for every Trace, worded by the caller, for example
	// why an installed bundle was not used.
	Notes []string

	// Timing, when set, is called at the end of each start-up phase with the
	// phase name, so `zaslon doctor --timing` can measure where time goes. The
	// caller owns the clock: the engine reads none.
	Timing func(phase string)

	// tolerant makes the policy files report their problems instead of
	// stopping the build, for [InspectPolicyFiles].
	tolerant bool
	// tables are the built-in data. Nil means the generated tables, a test sets
	// the YAML sources here to prove both give the same engine.
	tables *Tables
	// bundleApplied is set once Bundle is part of tables.
	bundleApplied bool
}

// mark reports the end of a start-up phase.
func (o Options) mark(phase string) {
	if o.Timing != nil {
		o.Timing(phase)
	}
}
