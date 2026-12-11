package shell

import (
	"errors"
	"fmt"
	"io/fs"
)

// Options configure an Analyzer. The zero value gives the defaults of the
// embedded data files.
type Options struct {
	// Limits overrides single limits. A zero field keeps the default.
	Limits Limits
	// Wrappers is the user's table of extra wrapper programs, in the format of
	// data/wrappers.yml with the keys subcommand and separator added. It is
	// merged with the built-in table and may not redefine a built-in name. Nil
	// means none. A malformed table is an error from New, never ignored.
	Wrappers []byte
}

// Analyzer turns command strings into an Analysis. It holds the loaded and
// validated tables and is immutable, so one Analyzer can be shared by any
// number of goroutines. Build it once with New and keep it: loading the tables
// costs far more than analysing one command line.
type Analyzer struct {
	cfg      *config
	handlers map[followKind]followHandler
}

// errUninitialised is what a zero Analyzer reports, instead of panicking.
var errUninitialised = errors.New("shell: the Analyzer was not built with New")

// New loads the embedded data files, validates them and applies the option
// overrides. It fails when the data is malformed or an override is invalid.
func New(opts Options) (*Analyzer, error) {
	return newFromFS(dataFS, opts)
}

// newFromFS is New with the data files taken from fsys.
func newFromFS(fsys fs.FS, opts Options) (*Analyzer, error) {
	cfg, err := loadConfig(fsys, opts.Limits, opts.Wrappers)
	if err != nil {
		return nil, fmt.Errorf("shell: load data: %w", err)
	}
	return &Analyzer{cfg: cfg, handlers: newHandlers()}, nil
}

// Limits returns the effective limits of the Analyzer: the defaults of the
// data files with the overrides applied.
func (a *Analyzer) Limits() Limits {
	if a == nil || a.cfg == nil {
		return Limits{}
	}
	return a.cfg.limits
}

// Analyze parses a Bash command string and resolves what can be resolved. It
// never panics, never takes more than a bounded amount of time and memory,
// and gives the same result for the same input. See the package comment for
// the model and its limits.
func (a *Analyzer) Analyze(src string) Analysis {
	if a == nil || a.cfg == nil {
		return failClosed(errUninitialised)
	}
	an := Analysis{Commands: []Command{}, Pipelines: [][]int{}}
	b := newBuilder(a, &an, src)
	b.guard(func() { b.run(src) })
	b.finish()
	return an
}

// failClosed is the result when no analysis can run: nothing can be trusted,
// so the caller must ask. The error text is the only note, it never contains
// the command.
func failClosed(err error) Analysis {
	return Analysis{
		Commands: []Command{}, Pipelines: [][]int{},
		Dynamic: true, Unparseable: true, Notes: []string{err.Error()},
	}
}
