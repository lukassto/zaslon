package cli

import (
	"context"
	"io"

	"github.com/lukassto/zaslon/internal/notices"
)

// licensesCmd is `zaslon licenses`: the third-party notices that are compiled
// into the binary, so a copy of the binary carries its own attribution.
type licensesCmd struct{ shared }

func (c licensesCmd) Run(_ context.Context, args []string) int {
	fs := c.newFlags("licenses")
	if done, code := c.parse(fs, args, "cli.usage.licenses"); done {
		return code
	}
	if fs.NArg() > 0 {
		return c.usageError("cli.usage.licenses", "")
	}
	if _, err := io.WriteString(c.Out, notices.Text()); err != nil {
		return c.fail(err)
	}
	return ExitOK
}
