package cli

import (
	"context"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/canary"
)

// canaryCmd is `zaslon canary plant|list|check|remove`. A canary is a decoy
// credential file that no legitimate work reads. Every subcommand is for a
// person: planting and removing change the guard, and even list and check
// tell where the traps are, which an agent must not learn. They refuse in an
// agent session, as a second line of defence next to the policy. The commands
// print references, ids, kinds and paths, never a decoy value.
type canaryCmd struct{ shared }

func (c canaryCmd) Run(_ context.Context, args []string) int {
	if len(args) == 0 {
		return c.usageError("cli.usage.canary", "")
	}
	switch args[0] {
	case "-h", "--help":
		c.print(c.Out, "cli.usage.canary")
		return ExitOK
	case "plant":
		return c.plant(args[1:])
	case "list":
		return c.list(args[1:])
	case "check":
		return c.check(args[1:])
	case "remove":
		return c.remove(args[1:])
	}
	return c.usageError("cli.usage.canary", "")
}

// open guards a subcommand: it refuses in an agent session and opens the
// registry. A non-zero code means the command is done.
func (c canaryCmd) open(name string) (*canary.Store, int) {
	if c.refuseAgent("canary "+name, c.guardConfig()) {
		return nil, ExitFail
	}
	res, err := c.resolve(nil)
	if err != nil {
		return nil, c.fail(err)
	}
	store, err := c.canaryStore(res.Config)
	if err != nil {
		return nil, c.fail(err)
	}
	return store, ExitOK
}

// hashConfig is the shape of the references.
func hashConfig() canary.HashConfig {
	cfg, _ := canary.DefaultConfig() // an embedded file, the store reports a damaged one
	return cfg.Hash
}

func (c canaryCmd) list(args []string) int {
	fs := c.newFlags("canary list")
	if done, code := c.parse(fs, args, "cli.usage.canary"); done {
		return code
	}
	if fs.NArg() > 0 {
		return c.usageError("cli.usage.canary", "")
	}
	store, code := c.open("list")
	if store == nil {
		return code
	}
	items, err := store.List()
	if err != nil {
		c.printf(c.Err, "cli.canary.registry_damaged", "error", c.errDetail(err))
	}
	if len(items) == 0 {
		c.print(c.Out, "cli.canary.list_empty")
	}
	hash := hashConfig()
	for _, it := range items {
		c.printf(c.Out, "cli.canary.list_row", "id", it.ID, "kind", it.Kind, "ref", it.Ref(hash), "path", it.Path)
	}
	if err != nil {
		return ExitFail
	}
	return ExitOK
}

func (c canaryCmd) check(args []string) int {
	fs := c.newFlags("canary check")
	if done, code := c.parse(fs, args, "cli.usage.canary"); done {
		return code
	}
	if fs.NArg() != 1 {
		return c.usageError("cli.usage.canary", "")
	}
	store, code := c.open("check")
	if store == nil {
		return code
	}
	path := fs.Arg(0)
	if !filepath.IsAbs(path) {
		path = filepath.Join(c.Platform.Cwd, path)
	}
	path = filepath.Clean(path)
	it, ok, err := store.Check(path)
	if err != nil {
		c.printf(c.Err, "cli.canary.registry_damaged", "error", c.errDetail(err))
	}
	if !ok {
		c.printf(c.Out, "cli.canary.check_none", "path", path)
		return ExitFail
	}
	c.printf(c.Out, "cli.canary.check_decoy", "path", path, "id", it.ID, "kind", it.Kind, "ref", it.Ref(hashConfig()))
	return ExitOK
}
