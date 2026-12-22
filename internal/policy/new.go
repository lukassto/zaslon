package policy

import (
	"fmt"
	"slices"
	"time"

	"github.com/lukassto/zaslon/internal/secrets"
	"github.com/lukassto/zaslon/internal/shell"
)

// New builds an engine from the embedded packs and the policy files named in
// the options. An invalid built-in pack, user policy or overlay is an error,
// an invalid or unpinned project policy is ignored and explained in every Trace.
func New(opts Options) (*Engine, error) {
	b, err := newBaseEngine(opts)
	if err != nil {
		return nil, err
	}
	if err := b.engine.loadRules(b.opts.Registry, b.deps, b.opts); err != nil {
		return nil, err
	}
	// The grants join after the examples ran: an example is a fixed claim about
	// a rule and must hold whatever a person granted on this machine.
	b.engine.grants = b.opts.Grants
	return b.engine, nil
}

// baseEngine is an engine without rules with what it was built from.
type baseEngine struct {
	engine *Engine
	deps   *deps
	// opts are the options after their defaults were filled in.
	opts Options
}

func newBaseEngine(opts Options) (baseEngine, error) {
	opts, err := withDefaults(opts)
	if err != nil {
		return baseEngine{}, err
	}
	cfg, err := configFrom(opts.tables.Defaults, opts.ConfigOverlay)
	if err != nil {
		return baseEngine{}, err
	}
	d, err := newDeps(cfg, opts.tables, opts.FS, opts.Now)
	if err != nil {
		return baseEngine{}, err
	}
	msgs, err := compileMessages(cfg)
	if err != nil {
		return baseEngine{}, err
	}
	opts.mark("config and lists")
	base, err := newBase(cfg, d, msgs, opts)
	if err != nil {
		return baseEngine{}, err
	}
	opts.mark("shell analyzer")
	base.notes = append(base.notes, opts.Notes...)
	return baseEngine{engine: base, deps: d, opts: opts}, nil
}

// withDefaults fills the options that have a default. The credential
// catalogue is built here only for callers that did not pass one; the shell
// analyzer likewise, in newBase.
func withDefaults(opts Options) (Options, error) {
	if opts.FS == nil {
		opts.FS = OSFS{}
	}
	if opts.Now == nil {
		opts.Now = func() time.Time { return time.Time{} }
	}
	if opts.Getenv == nil {
		opts.Getenv = func(string) string { return "" }
	}
	if opts.Credentials == nil {
		r, err := secrets.New(secrets.Options{})
		if err != nil {
			return opts, fmt.Errorf("policy: build credential catalogue: %w", err)
		}
		opts.Credentials = NewSecretsCatalogue(r)
		opts.mark("credential catalogue")
	}
	if opts.Registry == nil {
		opts.Registry = DefaultRegistry()
	}
	if opts.tables == nil {
		t, err := builtinTables()
		if err != nil {
			return opts, err
		}
		opts.tables = t
	}
	opts, err := withBundle(opts)
	opts.mark("tables")
	return opts, err
}

// withBundle layers the installed bundle over the tables, once.
func withBundle(opts Options) (Options, error) {
	if opts.Bundle == nil || opts.bundleApplied {
		return opts, nil
	}
	t, err := opts.Bundle.apply(opts.tables)
	if err != nil {
		return opts, err
	}
	opts.tables, opts.bundleApplied = t, true
	return opts, nil
}

// loadRules builds the packs, the extra protected paths and the policy layers.
func (e *Engine) loadRules(reg Registry, d *deps, opts Options) error {
	rules, err := loadPacks(e, reg, d, opts.tables, opts.CheckBuiltinExamples)
	if err != nil {
		return err
	}
	extra, err := protectedPathRule(reg, d, opts.tables, guardedPolicyPaths(opts))
	if err != nil {
		return err
	}
	rules = append(rules, extra...)
	e.rules = rules
	opts.mark("built-in rules")
	err = e.addLayers(reg, d, opts)
	opts.mark("policy files")
	if err != nil {
		return err
	}
	return e.protectFactFiles(reg, d, opts.tables, opts.Home)
}

func newBase(cfg *Config, d *deps, msgs messages, opts Options) (*Engine, error) {
	tier, err := parseTier(cfg.Taint.EscalateFrom)
	if err != nil {
		return nil, err
	}
	sh := opts.Shell
	if sh == nil {
		a, err := shell.New(shell.Options{})
		if err != nil {
			return nil, fmt.Errorf("policy: build shell analyzer: %w", err)
		}
		sh = a
	}
	content, err := newContentSet(cfg, d)
	if err != nil {
		return nil, err
	}
	return &Engine{
		content: content,
		creds:   opts.Credentials, shell: sh, canary: opts.Canary, context: opts.Context, cfg: cfg, fs: opts.FS, getenv: opts.Getenv,
		targets: d.targets, access: d.access, fold: d.fold,
		redirects: map[string]RedirectSpec{}, taintAt: tier, gated: toSet(cfg.Taint.GatedCaps), msgs: msgs, quick: newQuickReject(cfg.QuickReject),
	}, nil
}

// protectedPathRule makes the rule for the extra guard paths of the options.
// Its texts are those of the self-protection pack: the spec is a copy of the
// pack's "configured-paths" rule with the paths filled in.
func protectedPathRule(reg Registry, d *deps, tb *Tables, paths []string) ([]Rule, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	pf, err := tb.pack("selfprotect")
	if err != nil {
		return nil, err
	}
	for i := range pf.Rules {
		if pf.Rules[i].ID != templateRuleID {
			continue
		}
		spec := pf.Rules[i]
		spec.PathsAny = append(append([]string(nil), spec.PathsAny...), paths...)
		r, err := reg.build(&spec, d.scoped(pf.Lists))
		if err != nil {
			return nil, err
		}
		return []Rule{r}, nil
	}
	return nil, fmt.Errorf("policy: pack selfprotect has no rule %s", templateRuleID)
}

// templateRuleID is the self-protection rule that receives Options.ProtectedPaths.
const templateRuleID = "selfprotect.configured-paths"

// factFilesRuleID is the self-protection rule that receives the paths of the
// file facts.
const factFilesRuleID = "selfprotect.fact-files"

// protectFactFiles denies an agent write to every file a file fact reads, with
// the texts of the rule of the self-protection pack. The facts decide whether a
// relaxation applies, so a file the agent can write would let it grant the
// relaxation to itself. The user's declaration is enough: nothing else has to
// list the path. A path below {project} is protected in every directory, because
// the rule does not know the project of a later call.
func (e *Engine) protectFactFiles(reg Registry, d *deps, tb *Tables, home string) error {
	facts := e.cfg.Context.FileFacts
	if len(facts) == 0 {
		return nil
	}
	pf, err := tb.pack("selfprotect")
	if err != nil {
		return err
	}
	for i := range pf.Rules {
		if pf.Rules[i].ID != factFilesRuleID {
			continue
		}
		spec := pf.Rules[i]
		spec.PathsAny = slices.Clone(spec.PathsAny)
		for _, f := range facts {
			spec.PathsAny = append(spec.PathsAny, guardGlobs(f.Path, home, false)...)
		}
		r, err := reg.build(&spec, d.scoped(pf.Lists))
		if err != nil {
			return err
		}
		e.rules = append(e.rules, r)
		return nil
	}
	return fmt.Errorf("policy: pack selfprotect has no rule %s", factFilesRuleID)
}
