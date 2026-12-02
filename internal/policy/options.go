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
	// CaseInsensitive reports whether file names compare without case, as on
	// macOS and Windows. Guard paths are compared lower-cased then.
	CaseInsensitive() bool
}

// ShellAnalyzer turns a shell line into a structured analysis. It is defined
// here, where it is consumed; *shell.Analyzer implements it.
type ShellAnalyzer interface {
	Analyze(src string) shell.Analysis
}

// TrustStore says which project policy files a person has pinned.
type TrustStore interface {
	// Pinned reports whether the lower-case hex SHA-256 of a project policy
	// file was pinned by a person.
	Pinned(sha256Hex string) bool
}

// HashSet is a [TrustStore] backed by a set of lower-case hex SHA-256 values.
type HashSet map[string]struct{}

// Pinned implements [TrustStore].
func (h HashSet) Pinned(sha256Hex string) bool {
	_, ok := h[sha256Hex]
	return ok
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
	// Trust holds the pinned project policy hashes. Nil pins nothing.
	Trust TrustStore
	// UserPolicy and ProjectPolicy are absolute policy file paths, read through
	// FS. A missing file is not an error. Empty means no such layer.
	UserPolicy, ProjectPolicy string
	// ConfigOverlay is an optional YAML document that overrides fields of the
	// embedded defaults. Unknown keys are an error.
	ConfigOverlay []byte
	// ProtectedPaths adds guard path globs (same syntax as in the packs) that
	// agents must not write, for example the exact config path of this install.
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
