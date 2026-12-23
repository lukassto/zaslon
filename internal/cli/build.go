package cli

import (
	"errors"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/blast"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/notify"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/taint/provenance"
	"github.com/lukassto/zaslon/internal/trust"
	"github.com/lukassto/zaslon/internal/version"
)

// engine builds the policy engine for a configuration.
func (s shared) engine(c config.Config, checkExamples bool) (app.Judge, error) {
	return s.engineWith(c, checkExamples, s.openCanary(c), nil)
}

// engineWith is engine with the decoy registry of the call, so that the hook
// can hand the same registry to the policy and to the evaluator.
func (s shared) engineWith(c config.Config, checkExamples bool, registry *app.Canary, onGrant func(app.GrantUse)) (app.Judge, error) {
	in, err := s.engineInputFor(c, checkExamples)
	if err != nil {
		return nil, err
	}
	if onGrant != nil {
		in.Grants = s.hookGrants(c, onGrant)
	}
	if registry != nil {
		in.Canary = registry // not assigned when nil: a nil pointer in the interface is not nil
	}
	return s.Engine(in)
}

// engineInputFor collects what the engine factory needs for a configuration.
func (s shared) engineInputFor(c config.Config, checkExamples bool) (EngineInput, error) {
	if s.Engine == nil {
		return EngineInput{}, errors.New("no policy engine is built into this binary")
	}
	trustPath, err := s.trustPath(c)
	if err != nil {
		return EngineInput{}, err
	}
	wrappers, err := s.wrappers(c)
	if err != nil {
		return EngineInput{}, err
	}
	protected, err := s.protectedPaths(c, trustPath)
	if err != nil {
		return EngineInput{}, err
	}
	bundle, notes := s.installedRules(c)
	return EngineInput{
		Wrappers:       wrappers,
		Bundle:         bundle,
		Notes:          notes,
		BundleFallback: s.Msg.Text("cli.rules.note_fallback"),
		Config:         c,
		Home:           s.Platform.Home,
		UserPolicy:     s.userPolicy(c),
		ProjectPolicy:  filepath.Join(s.projectDir(), c.Policy.ProjectFile),
		Lookup:         s.policyLookup(c, true),
		Trust:          trust.Open(s.FS, trustPath),
		ProtectedPaths: protected,
		CheckExamples:  checkExamples,
		Grants:         s.hookGrants(c, nil),
	}, nil
}

// protectedPaths lists the files and directories the engine keeps out of the
// agent's reach besides the policy files it finds itself: the config, the trust
// store, the wrapper table, and the state directory with everything in it (audit
// anchors, approvals, the sidecars of the notices). The engine guards each of
// them together with the directories above it.
func (s shared) protectedPaths(c config.Config, trustPath string) ([]string, error) {
	state, err := s.stateDir(c)
	if err != nil {
		return nil, err
	}
	wrappersPath, _ := s.wrappersFile(c)
	paths := []string{s.configPath(), trustPath, wrappersPath, state + "/**"}
	if cfg, err := notify.DefaultConfig(); err == nil {
		// notify.yml names where messages go and which credential they use.
		paths = append(paths, s.notifySettingsPath(cfg))
	}
	if s.Platform.ZaslonHome != "" {
		// The whole directory, with the guards on the directories above it.
		paths = append(paths, s.Platform.ZaslonHome+"/**")
	}
	return paths, nil
}

// policyLookup says where the engine finds policy files besides the user's
// own: the configured directories (left out when withDirs is false, for a
// comparison that stands in for the whole user layer) and the project policy of
// the project directory and, below the ceiling, of the directories above it.
func (s shared) policyLookup(c config.Config, withDirs bool) policy.Lookup {
	lk := policy.Lookup{
		ProjectDir: s.projectDir(), ProjectRel: c.Policy.ProjectFile,
		TrustedTrees: c.Policy.TrustedTrees,
	}
	if withDirs {
		lk.Dirs = c.Policy.Dirs
	}
	if c.Policy.Ancestors {
		lk.Ceiling = c.Policy.AncestorCeiling
		if lk.Ceiling == "" {
			lk.Ceiling = s.Platform.Home
		}
	}
	return lk
}

// newEvaluator wires the app layer for one hook process. A trust state that
// cannot be opened degrades to "everything is tainted" and an audit log that
// cannot be opened is skipped with a note on stderr: neither may lower the
// verdict, and only a missing engine stops the setup.
func (s shared) newEvaluator(res config.Resolved) (*app.Evaluator, error) {
	c := res.Config
	registry := s.openCanary(c)
	// Without a grant service no use is recorded, and no verdict changes.
	svc, _ := s.grantService(c)
	judge, err := s.engineWith(c, false, registry, svc.RecordUse)
	if err != nil {
		return nil, err
	}
	mon, err := monitorFor(res, judge)
	if err != nil {
		return nil, err
	}
	redirect, err := s.redirectSetting(c)
	if err != nil {
		return nil, err
	}
	store := s.openTaint(c)
	wrappers, err := s.wrappers(c)
	if err != nil {
		return nil, err
	}
	deps := app.Deps{
		Wrappers:      wrappers,
		Redirect:      redirect,
		Monitor:       mon,
		Canary:        registry,
		Judge:         judge,
		Taint:         store,
		Msg:           s.Msg,
		OnError:       func(err error) { s.printf(s.Err, "cli.hook.warning", "error", s.errText(err)) },
		Call:          app.CallContext{Home: s.Platform.Home, ProjectDir: s.Getenv(envProjectDir)},
		Version:       version.Version,
		Approvals:     s.hookApprovals(c),
		CommandGrants: s.hookCommandGrants(c, svc.RecordUse),
		ToolClasses:   s.hookToolClasses(c),
	}
	deps.Blast = s.newBlast(c)
	deps.Provenance = &lazyProvenance{open: func() app.Provenance { return s.openProvenance(c) }}
	if c.Audit.Enabled {
		deps.Audit = &lazyAudit{open: func() app.AuditSink { return s.openAudit(c) }}
	}
	deps.Notify = s.notifier(c)
	deps.Fingerprints = s.openFingerprints(store)
	deps.TrustedHosts = s.trustedHosts(c)
	deps.DeniedPaths = &app.DeniedPaths{Window: c.DeniedPathWindow(), Now: s.Now}
	deps.TaintRelease = &app.TaintRelease{HeldWindow: c.HeldCallWindow(), Now: s.Now}
	deps.TrustedUse = s.trustedUse(store)
	deps.OwnWritten = s.ownWritten(c)
	deps.AskRepeat = s.askRepeat(c, store)
	if deps.MCP, err = s.openMCP(c); err != nil {
		return nil, err
	}
	return app.New(deps)
}

// openFingerprints builds the session secret fingerprints on top of the taint
// store. Without a usable store, or without a random source, there are none, and
// the note on stderr says so: the rest of the guard does not depend on them.
func (s shared) openFingerprints(store app.TaintStore) *app.Fingerprints {
	files, ok := store.(app.SessionFiles)
	if !ok || s.Canary.Rand == nil {
		return nil
	}
	f, err := app.NewFingerprints(files, s.Canary.Rand)
	if err != nil {
		s.printf(s.Err, "cli.hook.warning", "error", s.errText(err))
		return nil
	}
	return f
}

// trustedHosts parses taint.trusted_hosts. A pattern that does not parse is
// reported and the whole list is dropped, so a typo trusts nothing instead of
// something unintended.
func (s shared) trustedHosts(c config.Config) taint.HostSet {
	set, err := taint.NewHostSet(c.Taint.TrustedHosts)
	if err != nil {
		s.printf(s.Err, "cli.hook.warning", "error", s.errText(err))
		return taint.HostSet{}
	}
	return set
}

// trustedUse records, for the dashboard, when a trusted pattern let a fetch
// pass. Without a usable taint store there is no record and nothing else
// changes. Errors are dropped on purpose: the record is a courtesy and must
// not turn into a warning on every fetch.
func (s shared) trustedUse(store app.TaintStore) func([]string) {
	st, ok := store.(*taint.Store)
	if !ok {
		return nil
	}
	return func(patterns []string) { _ = st.RecordTrustedUse(s.Now(), patterns) }
}

func (s shared) openTaint(c config.Config) app.TaintStore {
	dir, err := s.stateDir(c)
	if err == nil {
		var store *taint.Store
		if store, err = taint.Open(dir, taint.WithDecay(c.TaintDecay())); err == nil {
			return store
		}
	}
	return unavailableTaint{err: err}
}

// openProvenance returns the value tracker for the state directory, or nil
// (feature off) when it cannot be opened. The taint store is unavailable in
// that case too and every session counts as tainted, which is the stricter side.
func (s shared) openProvenance(c config.Config) app.Provenance {
	dir, err := s.stateDir(c)
	if err != nil {
		return nil
	}
	tr, err := provenance.Open(dir, provenance.WithResearchFetch(c.Provenance.ResearchFetch))
	if err != nil {
		s.printf(s.Err, "cli.hook.warning", "error", s.errText(err))
		return nil
	}
	return tr
}

// openAudit returns the audit log, or nil with a note when it cannot be opened.
func (s shared) openAudit(c config.Config) app.AuditSink {
	path, err := s.auditPath(c)
	if err == nil {
		var log *audit.Log
		if log, err = audit.Open(path); err == nil {
			return log
		}
	}
	s.printf(s.Err, "cli.hook.warning", "error", s.errText(err))
	return nil
}

// unavailableTaint is the trust state of a process that cannot reach its state
// directory: every session counts as tainted by untrusted content, which is
// what the taint package itself returns for damaged state.
type unavailableTaint struct{ err error }

func (u unavailableTaint) Get(string) (taint.State, error) {
	return taint.State{Tainted: true, Tier: taint.TierUntrusted}, u.err
}

func (u unavailableTaint) Mark(string, taint.Source, ...taint.MarkOption) error { return u.err }

func (u unavailableTaint) Block(string) error { return u.err }

// newBlast builds the blast radius line from the config. It is nil when the
// feature is off or the composition root gave no file system, so a test or a
// host without one measures nothing.
func (s shared) newBlast(c config.Config) *app.Blast {
	if !c.Blast.Enabled || s.BlastFS == nil {
		return nil
	}
	m := blast.Measurer{
		FS: s.BlastFS, Git: s.BlastGit, Now: s.Now,
		Limits: blast.Limits{
			MaxEntries: c.Blast.MaxEntries, MaxDepth: c.Blast.MaxDepth,
			MaxGitBytes: c.Blast.MaxGitBytes, GitCap: c.Blast.GitCap,
		},
	}
	return app.NewBlast(m, c.BlastBudget(), s.Msg)
}

// askRepeat builds the repeat notice of asks on top of the taint store.
// Without a usable store, or with ask.repeat_notice_after at 0, there is none.
func (s shared) askRepeat(c config.Config, store app.TaintStore) *app.AskRepeat {
	files, ok := store.(app.SessionFiles)
	if !ok || c.Ask.RepeatNoticeAfter <= 0 {
		return nil
	}
	return &app.AskRepeat{After: c.Ask.RepeatNoticeAfter, Counter: app.NewSessionAskCounter(files)}
}

// ownWritten builds the own written file setting. It is nil, which is off, unless
// taint.own_written_files is true and the composition root gave a file system.
func (s shared) ownWritten(c config.Config) *app.OwnWritten {
	if !c.Taint.OwnWrittenFiles || s.WrittenFS == nil {
		return nil
	}
	return &app.OwnWritten{FS: s.WrittenFS}
}
