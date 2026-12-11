package cli

import (
	"context"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/trust"
)

// trustCmd is `zaslon trust PATH...`: a person pins the SHA-256 of policy
// files, each under its own path. It refuses in an agent session, because a pin
// made by the agent would let the agent widen its own policy.
type trustCmd struct{ shared }

func (c trustCmd) Run(_ context.Context, args []string) int {
	fs := c.newFlags("trust")
	if done, code := c.parse(fs, args, "cli.usage.trust"); done {
		return code
	}
	if fs.NArg() < 1 {
		return c.usageError("cli.usage.trust", "")
	}
	cfg := c.guardConfig()
	if c.refuseAgent("trust", cfg) || !c.confirmWeakening("trust") {
		return ExitFail
	}
	// Every file is read before the first pin is written, so a typo in the
	// last path does not leave a half-pinned set behind.
	type pending struct {
		path string
		data []byte
	}
	files := make([]pending, 0, fs.NArg())
	for _, arg := range fs.Args() {
		path := arg
		if !filepath.IsAbs(path) {
			path = filepath.Join(c.Platform.Cwd, path)
		}
		path = filepath.Clean(path)
		data, err := c.FS.ReadFile(path)
		if err != nil {
			return c.fail(err)
		}
		files = append(files, pending{path, data})
	}
	storePath, err := c.trustPath(cfg)
	if err != nil {
		return c.fail(err)
	}
	store := trust.Open(c.FS, storePath)
	for _, f := range files {
		hash, err := store.Pin(f.path, f.data)
		if err != nil {
			return c.fail(err)
		}
		c.printf(c.Out, "cli.trust.pinned", "path", f.path, "hash", hash)
	}
	return ExitOK
}
