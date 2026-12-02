package cli

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/audit"
)

// monitorCmd is `zaslon monitor report [--file F]`: it summarises, per rule,
// what the audit log recorded as observed only, so rules can be tuned before
// they are enforced.
type monitorCmd struct{ shared }

// ruleTally counts the verdicts that would have applied for one rule.
type ruleTally struct {
	rule      string
	ask, deny int
}

func (t ruleTally) total() int { return t.ask + t.deny }

func (c monitorCmd) Run(_ context.Context, args []string) int {
	switch {
	case len(args) > 0 && (args[0] == "-h" || args[0] == "--help"):
		c.print(c.Out, "cli.usage.monitor")
		return ExitOK
	case len(args) == 0 || args[0] != "report":
		return c.usageError("cli.usage.monitor", "")
	}
	fl := c.newFlags("monitor report")
	file := fl.String("file", "", "")
	if done, code := c.parse(fl, args[1:], "cli.usage.monitor"); done {
		return code
	}
	if fl.NArg() > 0 {
		return c.usageError("cli.usage.monitor", "")
	}
	path, err := c.logPath(*file)
	if err != nil {
		return c.fail(err)
	}
	return c.report(path)
}

// logPath is the file flag, or the configured audit log when it is empty.
func (c monitorCmd) logPath(file string) (string, error) {
	if file != "" {
		return file, nil
	}
	res, err := c.resolve(nil)
	if err != nil {
		return "", err
	}
	return c.auditPath(res.Config)
}

// report reads the log and prints one line per rule, the busiest first.
func (c monitorCmd) report(path string) int {
	tallies := map[string]*ruleTally{}
	rep, err := audit.Scan(path, func(e audit.Entry) {
		if e.Event != "pre" || !e.Monitored {
			return
		}
		t := tallies[e.Rule]
		if t == nil {
			t = &ruleTally{rule: e.Rule}
			tallies[e.Rule] = t
		}
		if e.Verdict == "deny" {
			t.deny++
		} else {
			t.ask++
		}
	})
	if errors.Is(err, fs.ErrNotExist) {
		c.printf(c.Err, "cli.audit.missing", "path", path)
		return ExitFail
	}
	if err != nil {
		return c.fail(err)
	}
	if !rep.OK {
		c.printf(c.Out, "cli.audit.status_broken")
		c.printf(c.Out, "cli.audit.first_break", "line", strconv.Itoa(rep.BadLine), "problem", rep.Problem)
	}
	c.printTallies(tallies)
	if !rep.OK {
		return ExitFail
	}
	return ExitOK
}

func (c monitorCmd) printTallies(tallies map[string]*ruleTally) {
	rows := make([]ruleTally, 0, len(tallies))
	for _, t := range tallies {
		rows = append(rows, *t)
	}
	slices.SortFunc(rows, func(a, b ruleTally) int {
		if a.total() != b.total() {
			return b.total() - a.total()
		}
		return strings.Compare(a.rule, b.rule)
	})
	if len(rows) == 0 {
		c.printf(c.Out, "cli.monitor.none")
		return
	}
	var ask, deny int
	for _, r := range rows {
		ask, deny = ask+r.ask, deny+r.deny
		c.printf(c.Out, "cli.monitor.row", "rule", r.rule, "ask", strconv.Itoa(r.ask), "deny", strconv.Itoa(r.deny))
	}
	c.printf(c.Out, "cli.monitor.total", "rules", strconv.Itoa(len(rows)), "ask", strconv.Itoa(ask), "deny", strconv.Itoa(deny))
}
