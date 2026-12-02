package cli

import (
	"context"
	"io"

	"github.com/lukassto/zaslon/internal/banner"
	"github.com/lukassto/zaslon/internal/version"
)

// bannerCmd is `zaslon banner`.
type bannerCmd struct{ shared }

func (c bannerCmd) Run(_ context.Context, args []string) int {
	fs := c.newFlags("banner")
	if done, code := c.parse(fs, args, "cli.usage.banner"); done {
		return code
	}
	return c.showBanner(false)
}

// showBanner draws the start screen, animated with the usage for the bare
// command on a terminal, still for `zaslon banner`. It is never on the hook
// path: hosts read a hook's output as data.
func (s shared) showBanner(animate bool) int {
	mode := banner.DetectMode(s.Getenv, s.Platform.StdoutTTY)
	if !animate {
		_, _ = io.WriteString(s.Out, banner.Static(mode, version.Version))
		return ExitOK
	}
	banner.Animate(s.Out, mode, version.Version, s.Sleep)
	_, _ = io.WriteString(s.Out, "\n")
	s.print(s.Out, "cli.usage.main")
	return ExitOK
}
