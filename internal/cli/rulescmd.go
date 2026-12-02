package cli

import (
	"context"
	"errors"
	"strconv"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/rulestore"
	"github.com/lukassto/zaslon/internal/version"
)

// rulesCmd is `zaslon rules status|list|update|rollback`: the signed rules
// bundle that replaces the built-in packs without a new binary. update and
// rollback change what protects the machine, so a person runs them and the
// terminal confirms, see rulesUpdate.
type rulesCmd struct{ shared }

func (c rulesCmd) Run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		return c.usageError("cli.usage.rules", "")
	}
	switch args[0] {
	case "status":
		return c.status(args[1:])
	case "list":
		return c.list(args[1:])
	case "update":
		return c.update(ctx, args[1:])
	case "rollback":
		return c.rollback(args[1:])
	case "-h", "--help", "help":
		c.print(c.Out, "cli.usage.rules")
		return ExitOK
	}
	return c.usageError("cli.usage.rules", c.Msg.Text("cli.rules.unknown", "name", args[0]))
}

// open resolves the config and opens the store.
func (c rulesCmd) open() (config.Resolved, rulestore.Store, error) {
	res, err := c.resolve(nil)
	if err != nil {
		return res, rulestore.Store{}, err
	}
	store, err := c.rulesStore(res.Config)
	return res, store, err
}

func (c rulesCmd) status(args []string) int {
	if len(args) != 0 {
		return c.usageError("cli.usage.rules", "")
	}
	_, store, err := c.open()
	if err != nil {
		return c.fail(err)
	}
	st, ok, err := store.State()
	if err != nil {
		return c.fail(err)
	}
	if !ok || st.Version == "" {
		c.printf(c.Out, "cli.rules.status_builtin", "binary", version.Version)
	} else {
		c.printf(c.Out, "cli.rules.status_installed", "version", st.Version, "age", c.ageText(st.InstalledAt), "binary", version.Version)
		if st.Previous != "" {
			c.printf(c.Out, "cli.rules.status_previous", "version", st.Previous)
		}
		if _, _, err := store.Load(); err != nil {
			c.printf(c.Out, "cli.rules.status_unusable", "detail", err.Error())
		}
	}
	if st.Available != "" {
		c.printf(c.Out, "cli.rules.status_available", "version", st.Available, "age", c.ageText(st.CheckedAt))
	}
	return ExitOK
}

func (c rulesCmd) list(args []string) int {
	if len(args) != 0 {
		return c.usageError("cli.usage.rules", "")
	}
	_, store, err := c.open()
	if err != nil {
		return c.fail(err)
	}
	b, _, lerr := store.Load()
	if lerr != nil {
		b = nil
		c.printf(c.Err, "cli.rules.status_unusable", "detail", lerr.Error())
	}
	packs, err := policy.ListPacks(b)
	if err != nil {
		return c.fail(err)
	}
	for _, p := range packs {
		source := c.Msg.Text("cli.rules.source_builtin")
		if p.FromBundle {
			source = c.Msg.Text("cli.rules.source_bundle", "version", b.Version())
		}
		c.printf(c.Out, "cli.rules.list_line", "pack", p.Name, "rules", strconv.Itoa(p.Rules), "source", source)
	}
	return ExitOK
}

func (c rulesCmd) rollback(args []string) int {
	if len(args) != 0 {
		return c.usageError("cli.usage.rules", "")
	}
	res, store, err := c.open()
	if err != nil {
		return c.fail(err)
	}
	if c.refuseAgent("rules rollback", res.Config) {
		return ExitFail
	}
	prev, err := store.Previous()
	if err != nil {
		return c.fail(errors.New(c.rulesError(err)))
	}
	if prev == nil {
		return c.fail(errors.New(c.Msg.Text("cli.rules.err_no_previous")))
	}
	if !c.confirmChange(res.Config, store, prev, "rules rollback") {
		return ExitFail
	}
	st, err := store.Rollback()
	if err != nil {
		return c.fail(errors.New(c.rulesError(err)))
	}
	if code := c.selftest(res.Config, store); code != ExitOK {
		return code
	}
	c.printf(c.Out, "cli.rules.rolled_back", "version", st.Version)
	return ExitOK
}
