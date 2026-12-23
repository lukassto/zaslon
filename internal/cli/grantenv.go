package cli

import (
	"bufio"
	"io"
	"path/filepath"
	"strings"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/grant"
	"github.com/lukassto/zaslon/internal/policy"
)

// grantConfig is the embedded limits of grants.
func (s shared) grantConfig() (grant.Config, error) { return grant.DefaultConfig() }

// grantStore opens the grants file in the state directory.
func (s shared) grantStore(c config.Config, gc grant.Config) (*grant.Store, error) {
	dir, err := s.stateDir(c)
	if err != nil {
		return nil, err
	}
	return grant.Open(s.FS, filepath.Join(dir, gc.FileName), gc), nil
}

// grantPath is where the grants file is.
func (s shared) grantPath(c config.Config, gc grant.Config) string {
	dir, err := s.stateDir(c)
	if err != nil {
		return gc.FileName
	}
	return filepath.Join(dir, gc.FileName)
}

// grantScopeEnv is what the check of a scope needs from this machine: the
// paths of this installation that no grant may touch, next to the fixed list
// of the limits.
func (s shared) grantScopeEnv(c config.Config) grant.ScopeEnv {
	env := grant.ScopeEnv{Home: s.Platform.Home, EvalLinks: s.EvalLinks, IsDir: s.isDir}
	protected := []string{s.configPath(), s.Platform.Binary, s.Platform.ZaslonHome, s.Platform.ManagedConfig, filepath.Dir(s.configPath())}
	if dir, err := s.stateDir(c); err == nil {
		protected = append(protected, dir)
	}
	if d := s.Getenv(envClaudeConfig); d != "" {
		protected = append(protected, d)
	}
	for _, p := range protected {
		if p != "" {
			env.Protected = append(env.Protected, filepath.ToSlash(p))
		}
	}
	return env
}

// isDir says whether a path is a directory that can be listed.
func (s shared) isDir(p string) bool {
	_, err := s.FS.ReadDir(p)
	return err == nil
}

// grantService builds the service of the commands.
func (s shared) grantService(c config.Config) (app.GrantService, error) {
	gc, err := s.grantConfig()
	if err != nil {
		return app.GrantService{}, err
	}
	store, err := s.grantStore(c, gc)
	if err != nil {
		return app.GrantService{}, err
	}
	svc := app.GrantService{Config: gc, Store: store, Scope: s.grantScopeEnv(c), Msg: s.Msg, Now: s.Now, RuleOK: s.commandRuleOK(c)}
	if c.Audit.Enabled {
		svc.Audit = &lazyAudit{open: func() app.AuditSink { return s.openAudit(c) }}
	}
	return svc, nil
}

// hookGrants is the checker the engine uses. A configuration or a state
// directory that cannot be had leaves it nil, which only keeps the verdicts as
// the rules gave them. onUse records a use in the audit log, nil records none.
func (s shared) hookGrants(c config.Config, onUse func(app.GrantUse)) policy.GrantChecker {
	gc, err := s.grantConfig()
	if err != nil {
		return nil
	}
	store, err := s.grantStore(c, gc)
	if err != nil {
		return nil
	}
	return &app.GrantGate{
		Config: gc, Source: store, Now: s.Now, OnUse: onUse,
		OnError: func(err error) { s.printf(s.Err, "cli.hook.warning", "error", s.errText(err)) },
	}
}

// ttyPrompter asks the questions of a forever grant on the controlling
// terminal. The answer is read raw: the second question compares a path.
type ttyPrompter struct {
	s shared
	r io.ReadCloser
	b *bufio.Reader
}

func (p *ttyPrompter) open() bool {
	if p.r != nil {
		return true
	}
	if p.s.Tty == nil {
		return false
	}
	r, err := p.s.Tty()
	if err != nil {
		return false
	}
	p.r, p.b = r, bufio.NewReader(r)
	return true
}

// Interactive implements [app.Prompter].
func (p *ttyPrompter) Interactive() bool { return p.open() }

// Ask implements [app.Prompter].
func (p *ttyPrompter) Ask(question string) (string, bool) {
	if !p.open() {
		return "", false
	}
	_, _ = io.WriteString(p.s.Out, question)
	line, err := p.b.ReadString('\n')
	if err != nil && line == "" {
		return "", false
	}
	return strings.TrimRight(line, "\r\n"), true
}

func (p *ttyPrompter) close() {
	if p.r != nil {
		_ = p.r.Close()
	}
}

// commandRuleOK says which rules a command grant may lower: the ones that
// approvals and releases may lower, and no locked rule of the packs in effect.
// A nil answer refuses every rule.
func (s shared) commandRuleOK(c config.Config) func(string) bool {
	ac, err := s.approvalConfig()
	if err != nil {
		return nil
	}
	bundle, _ := s.installedRules(c)
	rules, err := policy.ListRules(bundle)
	if err != nil {
		return nil
	}
	known := map[string]bool{}
	for _, r := range rules {
		known[r.ID] = !r.Locked
	}
	return func(rule string) bool { return known[rule] && ac.ReleaseEligible(rule) }
}

// hookCommandGrants is the lowering of command grants for the hook. It is nil
// while the owner's switch is off, read from the files like the rest of the
// hook configuration, so no command grant in the file is even read. onUse
// records a use in the audit log.
func (s shared) hookCommandGrants(c config.Config, onUse func(app.GrantUse)) *app.CommandGrants {
	if !c.Grant.CommandsEnabled {
		return nil
	}
	gc, err := s.grantConfig()
	if err != nil {
		return nil
	}
	store, err := s.grantStore(c, gc)
	if err != nil {
		return nil
	}
	ac, err := s.approvalConfig()
	if err != nil {
		return nil
	}
	wrappers, err := s.wrappers(c)
	if err != nil {
		return nil
	}
	return &app.CommandGrants{
		Enabled: true, Config: gc, Rules: ac, Source: store, Shaper: approval.NewShaperWith(ac, wrappers),
		Now: s.Now, OnUse: onUse,
		OnError: func(err error) { s.printf(s.Err, "cli.hook.warning", "error", s.errText(err)) },
	}
}
