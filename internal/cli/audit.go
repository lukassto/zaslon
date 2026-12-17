package cli

import (
	"context"
	"errors"
	"io/fs"
	"strconv"

	"github.com/lukassto/zaslon/internal/audit"
)

// auditCmd is `zaslon audit`: verify, anchor, keygen, show, stats, export and verify-export.
type auditCmd struct{ shared }

func (c auditCmd) Run(ctx context.Context, args []string) int {
	switch {
	case len(args) > 0 && (args[0] == "-h" || args[0] == "--help"):
		c.print(c.Out, "cli.usage.audit")
		return ExitOK
	case len(args) == 0:
		return c.usageError("cli.usage.audit", "")
	}
	return c.dispatch(ctx, args[0], args[1:])
}

func (c auditCmd) dispatch(ctx context.Context, sub string, args []string) int {
	switch sub {
	case "verify":
		return c.verifyArgs(args)
	case "anchor":
		return c.anchorArgs(ctx, args)
	case "keygen":
		return c.keygenArgs(ctx, args)
	case "show":
		return c.showArgs(ctx, args)
	case "stats":
		return c.statsArgs(args)
	case "export":
		return c.exportArgs(args)
	case "verify-export":
		return c.verifyExportArgs(args)
	}
	return c.usageError("cli.usage.audit", "")
}

// verifyArgs handles the flags of `audit verify`.
func (c auditCmd) verifyArgs(args []string) int {
	fs := c.newFlags("audit verify")
	file := fs.String("file", "", "")
	anchorArg := fs.String("anchor", "", "")
	pubkey := fs.String("pubkey", "", "")
	if done, code := c.parse(fs, args, "cli.usage.audit"); done {
		return code
	}
	if fs.NArg() > 0 {
		return c.usageError("cli.usage.audit", "")
	}
	path := *file
	if path == "" {
		res, err := c.resolve(nil)
		if err != nil {
			return c.fail(err)
		}
		if path, err = c.auditPath(res.Config); err != nil {
			return c.fail(err)
		}
	}
	return c.verify(path, *anchorArg, *pubkey)
}

// verify prints a stable, line oriented report on stdout. A missing file is
// an error: verifying nothing must not look like success.
func (c auditCmd) verify(path, anchorArg, pubkey string) int {
	monitored := 0
	check, err := c.prepareAnchors(anchorArg)
	if err != nil {
		return c.fail(err)
	}
	rep, err := audit.Scan(path, func(e audit.Entry) {
		if e.Monitored {
			monitored++
		}
		check.visit(e)
	})
	if errors.Is(err, fs.ErrNotExist) {
		c.printf(c.Err, "cli.audit.missing", "path", path)
		return ExitFail
	}
	if err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.audit.file", "path", path)
	return c.report(rep, monitored, check, pubkey)
}

// reportFiles says that the walk read rotated files, and when the chain is
// shorter than the log ever was.
func (c auditCmd) reportFiles(rep audit.Report) {
	if rep.Files > 1 {
		c.printf(c.Out, "cli.audit.files", "count", strconv.Itoa(rep.Files))
	}
	if rep.Files > 0 && !rep.StartsChain {
		c.printf(c.Out, "cli.audit.chain_late")
	}
}

// report prints the result of the walk and of the anchor check.
func (c auditCmd) report(rep audit.Report, monitored int, check *anchorCheck, pubkey string) int {
	c.printf(c.Out, "cli.audit.entries", "count", strconv.Itoa(rep.Entries))
	c.reportFiles(rep)
	if monitored > 0 {
		c.printf(c.Out, "cli.audit.monitored", "count", strconv.Itoa(monitored))
	}
	if rep.Truncated {
		c.printf(c.Out, "cli.audit.truncated")
	}
	if !rep.OK {
		c.printf(c.Out, "cli.audit.status_broken")
		c.printf(c.Out, "cli.audit.first_break", "line", strconv.Itoa(rep.BadLine), "problem", rep.Problem)
		if rep.BadFile != "" {
			c.printf(c.Out, "cli.audit.break_file", "path", rep.BadFile)
		}
		return ExitFail
	}
	if check.active() && !c.reportAnchors(check, pubkey) {
		c.printf(c.Out, "cli.audit.status_broken")
		return ExitFail
	}
	c.printf(c.Out, "cli.audit.status_ok")
	if rep.LastHash != "" {
		c.printf(c.Out, "cli.audit.last_hash", "hash", rep.LastHash)
		c.printf(c.Err, "cli.audit.advice")
	}
	return ExitOK
}
