package cli

import (
	"context"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/trust"
)

// trustCmd is `zaslon trust PATH`: a person pins the SHA-256 of a project
// policy file. It refuses in an agent session, because a pin made by the
// agent would let the agent widen its own policy.
type trustCmd struct{ shared }

func (c trustCmd) Run(_ context.Context, args []string) int {
	fs := c.newFlags("trust")
	if done, code := c.parse(fs, args, "cli.usage.trust"); done {
		return code
	}
	if fs.NArg() != 1 {
		return c.usageError("cli.usage.trust", "")
	}
	cfg := c.guardConfig()
	if c.refuseAgent("trust", cfg) || !c.confirmWeakening("trust") {
		return ExitFail
	}
	path := fs.Arg(0)
	if !filepath.IsAbs(path) {
		path = filepath.Join(c.Platform.Cwd, path)
	}
	path = filepath.Clean(path)
	data, err := c.FS.ReadFile(path)
	if err != nil {
		return c.fail(err)
	}
	storePath, err := c.trustPath(cfg)
	if err != nil {
		return c.fail(err)
	}
	hash, err := trust.Open(c.FS, storePath).Pin(path, data)
	if err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.trust.pinned", "path", path, "hash", hash)
	return ExitOK
}
