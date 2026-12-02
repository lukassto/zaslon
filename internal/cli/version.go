package cli

import (
	"context"
	"fmt"

	"github.com/lukassto/zaslon/internal/version"
)

// versionCmd is `zaslon version`.
type versionCmd struct{ shared }

func (c versionCmd) Run(_ context.Context, args []string) int {
	fs := c.newFlags("version")
	if done, code := c.parse(fs, args, "cli.usage.version"); done {
		return code
	}
	_, _ = fmt.Fprintln(c.Out, version.String())
	return ExitOK
}
