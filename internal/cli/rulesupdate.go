package cli

import (
	"context"
	"errors"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/rulestore"
	"github.com/lukassto/zaslon/internal/try"
	"github.com/lukassto/zaslon/internal/update"
	"github.com/lukassto/zaslon/internal/version"
)

const (
	cmdRulesUpdate   = "rules update"
	cmdRulesRollback = "rules rollback"
)

// update downloads the rules bundle of a release, shows what it changes and
// installs it after the confirmation. The checks run in this order, each one
// refuses the bundle: the release checksum file's attestation, the bundle's
// checksum, its manifest and hashes, the schema and binary range, the guard
// packs, the version order and the examples of every rule.
func (c rulesCmd) update(ctx context.Context, args []string) int {
	fl, done, code := c.updateFlags(args)
	if done {
		return code
	}
	res, store, err := c.open()
	if err != nil {
		return c.fail(err)
	}
	if c.refuseAgent(cmdRulesUpdate, res.Config) {
		return ExitFail
	}
	st, _, err := store.State()
	if err != nil {
		return c.fail(err)
	}
	dl, cleanup, err := c.downloader(res)
	if err != nil {
		return c.fail(err)
	}
	defer cleanup()
	found, err := dl.Check(ctx, baselineOf(st), fl.pin)
	if err != nil {
		return c.rulesFail(err)
	}
	if code, done := c.relation(store, found, fl.check); done {
		return code
	}
	if fl.dryRun {
		c.printf(c.Out, "cli.rules.dry_run", "version", found.Release.Version.String())
		return ExitOK
	}
	raw, err := dl.Fetch(ctx, found.Release)
	if err != nil {
		return c.rulesFail(err)
	}
	return c.install(res.Config, store, raw)
}

// baselineOf is the version a release must be newer than: the installed
// bundle, or the binary when none is installed.
func baselineOf(st rulestore.State) string {
	if st.Version != "" {
		return st.Version
	}
	return version.Version
}

// rulesUpdateFlags are the flags of `zaslon rules update`.
type rulesUpdateFlags struct {
	check, dryRun bool
	pin           string
}

// updateFlags parses the flags. done is true when the command is finished, with
// the exit code.
func (c rulesCmd) updateFlags(args []string) (fl rulesUpdateFlags, done bool, code int) {
	fs := c.newFlags(cmdRulesUpdate)
	fs.BoolVar(&fl.check, "check", false, "")
	fs.BoolVar(&fl.dryRun, "dry-run", false, "")
	fs.StringVar(&fl.pin, "version", "", "")
	if done, code := c.parse(fs, args, "cli.usage.rules"); done {
		return fl, true, code
	}
	if fs.NArg() != 0 {
		return fl, true, c.usageError("cli.usage.rules", "")
	}
	return fl, false, ExitOK
}

// relation reports how the release compares with what is installed. It returns
// done when nothing is left to do.
func (c rulesCmd) relation(store rulestore.Store, found update.CheckResult, check bool) (int, bool) {
	latest := found.Release.Version.String()
	switch found.Relation {
	case update.RelationNewer:
		c.printf(c.Out, "cli.rules.available", "version", latest, "current", found.Current.String())
		if check {
			if err := store.NoteAvailable(latest); err != nil {
				return c.fail(err), true
			}
		}
		return ExitOK, check
	case update.RelationSame:
		c.printf(c.Out, "cli.rules.up_to_date", "current", found.Current.String())
		if err := store.NoteAvailable(""); err != nil {
			return c.fail(err), true
		}
		return ExitOK, true
	case update.RelationOlder:
		return c.fail(errors.New(c.Msg.Text("cli.rules.err_downgrade", "version", latest, "current", found.Current.String()))), true
	case update.RelationUnknown:
	}
	return c.fail(errors.New(c.Msg.Text("cli.rules.err_unknown_version", "current", version.Version))), true
}

// install checks the downloaded bundle, shows the diff, asks and installs.
func (c rulesCmd) install(cfg config.Config, store rulestore.Store, raw []byte) int {
	next, err := policy.ReadBundle(raw, version.Version)
	if err != nil {
		return c.fail(errors.New(c.rulesError(err)))
	}
	if !c.confirmChange(cfg, store, next, cmdRulesUpdate) {
		return ExitFail
	}
	st, err := store.Install(raw)
	if err != nil {
		return c.fail(errors.New(c.rulesError(err)))
	}
	if code := c.selftest(cfg, store); code != ExitOK {
		return code
	}
	c.printf(c.Out, "cli.rules.installed", "version", st.Version)
	return ExitOK
}

// confirmChange compares the installed rules with next, shows the difference
// and asks for the confirmation. A bundle that makes the guard packs weaker
// than the built-in ones is refused here and cannot be confirmed.
func (c rulesCmd) confirmChange(cfg config.Config, store rulestore.Store, next *policy.Bundle, command string) bool {
	cur, _, err := store.Load()
	if err != nil {
		cur = nil // compare with the built-in rules when the installed bundle is damaged
	}
	diff, err := policy.CompareBundles(c.diffOptions(cfg), cur, next)
	if err != nil {
		c.printf(c.Err, "cli.error_plain", "error", c.rulesError(err))
		return false
	}
	if len(diff.Guard) > 0 {
		c.printf(c.Err, "cli.rules.guard_probe", "count", itoa(len(diff.Guard)), "example", diff.Guard[0])
		c.printf(c.Err, "cli.error_plain", "error", c.Msg.Text("cli.rules.err_guard", "detail", policy.ErrBundleWeakensGuard.Error()))
		return false
	}
	c.showDiff(diff)
	return c.confirmRules(command, diff, next.Version())
}

// confirmRules asks on the terminal. Rules that only tighten need the yes. Rules
// that make any input less strict need the possession factor too, like every
// command that weakens protection.
func (c rulesCmd) confirmRules(command string, diff policy.Diff, target string) bool {
	if diff.Weakening > 0 {
		c.printf(c.Out, "cli.rules.weakening", "count", itoa(diff.Weakening))
		return c.ttyWeaken(command, "cli.rules.confirm_weaken", "version", target)
	}
	return c.ttyAnswer(command, "cli.rules.confirm", "version", target)
}

// showDiff prints the verdict changes in a fixed order.
func (c rulesCmd) showDiff(d policy.Diff) {
	c.printf(c.Out, "cli.rules.diff_header", "probes", itoa(d.Probes))
	pairs := [][2]policy.Verdict{
		{policy.Ask, policy.Deny},
		{policy.Deny, policy.Ask},
		{policy.Allow, policy.Ask},
		{policy.Ask, policy.Allow},
		{policy.Allow, policy.Deny},
		{policy.Deny, policy.Allow},
	}
	const core = 4 // the first four are always shown, the others only when they occur
	for i, p := range pairs {
		if n := d.Count(p[0], p[1]); n > 0 || i < core {
			c.printf(c.Out, "cli.rules.diff_line", "from", string(p[0]), "to", string(p[1]), "count", itoa(n))
		}
	}
}

// selftest builds the engine from the store the way the hook does and runs the
// examples of every rule. A bundle that fails is taken out again.
func (c rulesCmd) selftest(cfg config.Config, store rulestore.Store) int {
	b, _, err := store.Load()
	if err == nil {
		err = policy.CheckBundle(c.diffOptions(cfg), b)
	}
	if err == nil {
		_, err = c.engine(cfg, true)
	}
	if err != nil {
		c.printf(c.Err, "cli.rules.selftest_failed", "detail", err.Error())
		if st, _, serr := store.State(); serr == nil && st.Previous != "" {
			_, err = store.Rollback()
		} else {
			err = store.Clear()
		}
		if err != nil {
			c.printf(c.Err, "cli.rules.revert_failed", "detail", err.Error())
		}
		return ExitFail
	}
	return ExitOK
}

// diffOptions are the engine options for the comparison: the preset of the
// config and an empty synthetic file system, so the verdicts do not depend on
// this machine and no probe touches the disk.
func (c rulesCmd) diffOptions(cfg config.Config) policy.Options {
	overlay, _ := config.PresetOverlay(cfg.Preset)
	return policy.Options{ConfigOverlay: overlay, FS: try.SyntheticFS{}}
}

// downloader wires internal/update to the real world. The settings update.url
// and update.timeout apply, like for `zaslon update`.
func (c rulesCmd) downloader(res config.Resolved) (*update.Rules, func(), error) {
	cfg, err := update.DefaultConfig()
	if err != nil {
		return nil, nil, err
	}
	if cfg, err = updateCmd(c).applySettings(cfg, res); err != nil {
		return nil, nil, err
	}
	if c.TempDir == nil {
		return nil, nil, errors.New(c.Msg.Text("cli.rules.no_temp_dir"))
	}
	stage, cleanup, err := c.TempDir("zaslon-rules-")
	if err != nil {
		return nil, nil, err
	}
	if c.Update.Tune != nil {
		c.Update.Tune(&cfg)
	}
	runner := update.ExecRunner{MaxOutput: cfg.Limits.CommandOutputBytes}
	w := c.Update
	if w.HTTP == nil {
		w.HTTP = update.NewHTTPClient(cfg, nil)
	}
	if w.Runner == nil || w.Finder == nil {
		w.Runner, w.Finder = runner, runner
	}
	r, err := update.NewRules(cfg, update.RulesDeps{
		HTTP: w.HTTP, FS: update.OSFS{}, Runner: w.Runner, Finder: w.Finder,
		Clock: clock{now: c.Now}, Env: c.Getenv, StageDir: stage, CurrentVersion: version.Version,
	})
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return r, cleanup, nil
}

// rulesFail words an error of internal/update with its catalogue.
func (c rulesCmd) rulesFail(err error) int {
	cat, cerr := update.DefaultCatalogue()
	if cerr != nil {
		return c.fail(err)
	}
	return c.fail(update.RenderError(cat, err))
}

// rulesError words an error of the bundle or the store.
func (c rulesCmd) rulesError(err error) string {
	keys := []struct {
		is  error
		key string
	}{
		{policy.ErrBundleSchema, "cli.rules.err_schema"},
		{policy.ErrBundleBinary, "cli.rules.err_binary"},
		{policy.ErrBundleWeakensGuard, "cli.rules.err_guard"},
		{policy.ErrBundleInvalid, "cli.rules.err_invalid"},
		{rulestore.ErrDowngrade, "cli.rules.err_store_downgrade"},
	}
	for _, k := range keys {
		if errors.Is(err, k.is) {
			return c.Msg.Text(k.key, "detail", err.Error())
		}
	}
	return c.Msg.Text("cli.rules.err_other", "detail", err.Error())
}
