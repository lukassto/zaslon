package update

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/steps"
)

// Deps is everything the composition root injects.
type Deps struct {
	HTTP      HTTPClient
	FS        FS
	Runner    Runner
	Finder    PathFinder
	Validator BinaryValidator
	Clock     Clock
	Prompter  Prompter
	// Env is the environment lookup. It serves the agent session refusal and
	// the optional GitHub token.
	Env func(string) string
	// Text is optional, the embedded English catalogue is the default.
	Text Messages
	// Signature is optional, the cosign based verifier is the default.
	Signature SignatureVerifier
	// Verifier is optional, the gh based verifier is the default.
	Verifier Verifier

	// Screen is what the output is, the zero value means plain lines.
	Screen Screen
	// Look is the look of the step list, the embedded one is the default.
	Look steps.Config

	Platform       Platform
	Target         string
	ProjectDir     string
	CurrentVersion string
}

// Command is `zaslon update`. The CLI builds it with New and calls Run.
type Command struct {
	cfg     Config
	deps    Deps
	look    steps.Config
	checker Checker
	updater Updater
}

// New wires the package. It fails on a missing dependency, so a wiring mistake
// is found at start up and never half way through an update.
func New(cfg Config, d Deps) (*Command, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if err := d.complete(cfg); err != nil {
		return nil, err
	}
	gh, err := NewGitHub(cfg, d.HTTP, d.Env, d.CurrentVersion)
	if err != nil {
		return nil, err
	}
	return &Command{
		cfg: cfg, deps: d, look: d.Look,
		checker: Checker{Source: gh, Clock: d.Clock},
		updater: Updater{
			Cfg: cfg, FS: d.FS, Source: gh, Signature: d.Signature, Verifier: d.Verifier, Validator: d.Validator, Clock: d.Clock,
			GOOS: d.Platform.GOOS, Doctor: PostChecker{Runner: d.Runner, Cfg: cfg.PostInstall},
			Version: VersionChecker{
				Runner: d.Runner, Args: cfg.VersionCheck.Args, Timeout: cfg.Timeouts.VersionCheck,
			},
		},
	}, nil
}

// complete checks the required dependencies and fills the optional ones.
func (d *Deps) complete(cfg Config) error {
	required := []bool{
		d.HTTP == nil, d.FS == nil, d.Runner == nil, d.Finder == nil, d.Validator == nil,
		d.Clock == nil, d.Prompter == nil, d.Target == "", d.Platform.GOOS == "",
	}
	if slices.Contains(required, true) {
		return errors.New("update: incomplete dependencies")
	}
	if d.Text == nil {
		cat, err := DefaultCatalogue()
		if err != nil {
			return err
		}
		d.Text = cat
	}
	if d.Look.LabelWidth == 0 {
		look, err := steps.DefaultConfig()
		if err != nil {
			return err
		}
		d.Look = look
	}
	if d.Signature == nil {
		d.Signature = NewCosignVerifier(cfg, d.Finder, d.Runner)
	}
	if d.Verifier == nil {
		d.Verifier = NewGHVerifier(cfg, d.Finder, d.Runner)
	}
	return nil
}

// RenderedError is an error whose message is the finished sentence for a
// person. The cause stays available through errors.Is and errors.As.
type RenderedError struct {
	Text string
	Err  error
}

func (e *RenderedError) Error() string { return e.Text }

// Unwrap returns the cause.
func (e *RenderedError) Unwrap() error { return e.Err }

// Run executes the update with the command line arguments after "update". It
// writes progress to stdout and returns nil only when the person got what was
// asked for: an installed update, a dry run, a check or "already current".
func (c *Command) Run(ctx context.Context, args []string, stdout io.Writer) error {
	out := printer{w: stdout, text: c.deps.Text}
	if err := c.run(ctx, args, out); err != nil {
		return c.render(err)
	}
	return nil
}

func (c *Command) render(err error) error { return RenderError(c.deps.Text, err) }

// RenderError words the errors of this package with the catalogue and returns
// them as a RenderedError that still matches the sentinel errors with
// errors.Is. An error without a wording is returned unchanged. The rules
// command uses it for the same texts as the binary update.
func RenderError(text Messages, err error) error {
	var texts []string
	for _, e := range leaves(err) {
		var upErr *Error
		if errors.As(e, &upErr) {
			texts = append(texts, text.Text(upErr.Key, upErr.Params...))
		}
	}
	if len(texts) == 0 {
		return err
	}
	return &RenderedError{Text: strings.Join(texts, "\n"), Err: err}
}

// leaves returns the errors of a joined error, so that a failure and the
// failure of its rollback are both told to the person.
func leaves(err error) []error {
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		errs := j.Unwrap()
		out := make([]error, 0, len(errs))
		for _, e := range errs {
			out = append(out, leaves(e)...)
		}
		return out
	}
	return []error{err}
}
