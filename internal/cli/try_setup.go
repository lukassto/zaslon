package cli

import (
	"bufio"
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/lukassto/zaslon/internal/try"
)

// trySetup creates the sandbox of `zaslon try --setup DIR`. It writes files, so
// like init it is for people: it refuses in an agent session and asks on a
// terminal unless --yes was given.
func (c tryCmd) trySetup(ctx context.Context, f tryFlags) int {
	if c.refuseAgent("try --setup", c.guardConfig()) {
		return ExitFail
	}
	fsys, ok := c.FS.(try.FS)
	if !ok {
		c.printf(c.Err, "cli.try.setup.no_fs")
		return ExitFail
	}
	guard := try.Guard{Home: c.Platform.Home, ConfigDir: c.Platform.ConfigDir, Cwd: c.Platform.Cwd, GOOS: c.Platform.GOOS}
	dir, err := try.CheckTarget(fsys, guard, f.setup)
	if err != nil {
		return c.refuseTarget(err)
	}
	guide := c.Msg.Text("cli.try.guide", "dir", dir)
	c.printf(c.Out, "cli.try.setup.plan", "dir", dir)
	for _, name := range try.Describe(guide) {
		c.printf(c.Out, "cli.try.setup.file", "file", name)
	}
	if !f.yes && !c.confirmSetup() {
		return ExitFail
	}
	if err := try.Setup(ctx, fsys, c.Runner, try.SetupOptions{Dir: dir, Guide: guide}); err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.try.setup.done", "dir", dir)
	return ExitOK
}

// refuseTarget prints why a directory was refused.
func (c tryCmd) refuseTarget(err error) int {
	var re *try.RefusalError
	if !errors.As(err, &re) {
		return c.fail(err)
	}
	path := filepath.Clean(re.Path)
	switch re.Code {
	case try.RefuseEmpty:
		c.printf(c.Err, "cli.try.refuse.empty")
	case try.RefuseHome:
		c.printf(c.Err, "cli.try.refuse.home", "path", path)
	case try.RefuseCredentials:
		c.printf(c.Err, "cli.try.refuse.credentials", "path", path)
	case try.RefuseSystem:
		c.printf(c.Err, "cli.try.refuse.system", "path", path)
	case try.RefuseNotEmpty:
		c.printf(c.Err, "cli.try.refuse.not_empty", "path", path)
	default:
		c.printf(c.Err, "cli.try.refuse.not_dir", "path", path)
	}
	return ExitFail
}

// confirmSetup asks on a terminal. Without one it refuses, because only a
// person may agree.
func (c tryCmd) confirmSetup() bool {
	if !c.Platform.StdinTTY {
		c.printf(c.Err, "cli.try.setup.need_yes")
		return false
	}
	c.print(c.Out, "cli.try.setup.confirm")
	line, _ := bufio.NewReader(c.In).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	c.printf(c.Err, "cli.try.setup.aborted")
	return false
}
