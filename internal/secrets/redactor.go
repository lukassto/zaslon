package secrets

import (
	"fmt"
	"io/fs"
	"runtime"

	"github.com/lukassto/zaslon/internal/decode"
	"github.com/lukassto/zaslon/internal/secrets/data"
	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// Options configure a Redactor. The zero value is the production setup.
type Options struct {
	// Limits override numeric bounds of the embedded data.
	Limits Limits
	// Data replaces the embedded data directory, for tests of the data
	// handling. Nil means the embedded files.
	Data fs.FS
	// FS is the view of the disk for symlink resolution. Nil means the real one.
	FS FileSystem
	// Lookup reads environment variables. It is used only when CredentialPath
	// is called without a home directory, to find one. Nil means no lookup.
	Lookup func(name string) (value string, ok bool)
	// Platform is the GOOS whose file system rules apply, which decides case
	// folding. Empty means the platform the program runs on.
	Platform string
	// Strict loads and fully validates every data file at New and compiles
	// every regular expression, so a bad file is an error there and not at the
	// first use. It costs tens of milliseconds, so it is meant for tests and
	// for a doctor command, not for the hook path.
	Strict bool
}

// Redactor owns the compiled rules, the credential path catalogue and the
// secret command table. It is safe for concurrent use. Parts load on first
// use, so a process that only checks paths never parses the redaction rules.
//
// A hook process starts fresh for every tool call, so New is built to be cheap:
// it reads only the small limits and names files, everything else waits for
// the first call that needs it. Long-lived callers should still build one
// Redactor and keep it.
type Redactor struct {
	data     fs.FS
	limits   spec.Limits
	override Limits
	names    spec.Names
	cls      *classifier
	posts    *posts
	scan     *structural
	repeat   *repeater

	fsys     FileSystem
	lookup   func(string) (string, bool)
	platform string

	rules lazy[*ruleEngine]
	paths lazy[*pathMatcher]
	cmds  lazy[*commandMatcher]
	dec   lazy[*decode.Decoder]
}

// New builds a Redactor from the options.
func New(opts Options) (*Redactor, error) {
	r := &Redactor{
		data: opts.Data, override: opts.Limits, fsys: opts.FS, lookup: opts.Lookup, platform: opts.Platform,
	}
	if r.data == nil {
		r.data = data.FS()
	}
	if r.fsys == nil {
		r.fsys = &osFileSystem{}
	}
	if r.platform == "" {
		r.platform = runtime.GOOS
	}
	if err := r.loadBase(); err != nil {
		return nil, err
	}
	if opts.Strict {
		if err := r.strictCheck(); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// loadBase reads the files every operation needs and builds the helpers that
// depend on them.
func (r *Redactor) loadBase() error {
	limits, err := spec.LoadLimits(r.data)
	if err != nil {
		return fmt.Errorf("secrets: %w", err)
	}
	if err := r.override.applyEngine(&limits); err != nil {
		return fmt.Errorf("secrets: %w", err)
	}
	names, err := spec.LoadNames(r.data)
	if err != nil {
		return fmt.Errorf("secrets: %w", err)
	}
	r.limits, r.names = limits, names
	r.cls = newClassifier(&r.names)
	r.posts = newPosts(r.cls, &r.names)
	r.scan = newStructural(&r.limits, r.cls)
	r.repeat = newRepeater(&r.limits)
	return nil
}

// strictCheck loads every lazy part and compiles every regex.
func (r *Redactor) strictCheck() error {
	if err := r.limits.CheckPatterns(); err != nil {
		return fmt.Errorf("secrets: %w", err)
	}
	eng, err := r.rules.get(r.buildRules)
	if err != nil {
		return err
	}
	if err := eng.idx.compileAll(); err != nil {
		return fmt.Errorf("secrets: %w", err)
	}
	if _, err := r.paths.get(r.buildPaths); err != nil {
		return err
	}
	_, err = r.cmds.get(r.buildCommands)
	return err
}

func (r *Redactor) buildRules() (*ruleEngine, error) {
	gen, extra, err := spec.LoadRules(r.data)
	if err != nil {
		return nil, fmt.Errorf("secrets: %w", err)
	}
	idx, err := buildIndex(&gen, &extra, r.limits.Priorities, r.posts)
	if err != nil {
		return nil, fmt.Errorf("secrets: %w", err)
	}
	return newRuleEngine(idx, r.limits), nil
}

// RuleCounts reports how many generated and hand-written regex rules exist.
// It exists for tests and for the policy layer's diagnostics.
func (r *Redactor) RuleCounts() (generated, extra int, err error) {
	eng, err := r.rules.get(r.buildRules)
	if err != nil {
		return 0, 0, err
	}
	return eng.idx.generated, eng.idx.extra, nil
}
