package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/audit/view"
)

// viewFlags are the flags the read-only audit views share.
type viewFlags struct {
	file, since, until, rule, verdict, tool, session *string
	monitored                                        *bool
}

func (c auditCmd) addViewFlags(fl *flag.FlagSet) viewFlags {
	return viewFlags{
		file: fl.String("file", "", ""), since: fl.String("since", "", ""), until: fl.String("until", "", ""), rule: fl.String("rule", "", ""),
		verdict: fl.String("verdict", "", ""), tool: fl.String("tool", "", ""), session: fl.String("session", "", ""),
		monitored: fl.Bool("monitored", false, ""),
	}
}

// filter builds the filter. A session is given as the host's id or as the
// stored hash, which is what the log and the views print.
func (c auditCmd) filter(v viewFlags) (view.Filter, error) {
	f := view.Filter{Rule: *v.rule, Verdict: *v.verdict, Tool: *v.tool, Monitored: *v.monitored}
	if *v.session != "" {
		f.Session = *v.session
		if len(f.Session) != len(audit.HashSession("x")) {
			f.Session = audit.HashSession(*v.session)
		}
	}
	if *v.since != "" {
		t, err := parseSince(*v.since, c.Now())
		if err != nil {
			return f, errors.New(c.Msg.Text("cli.audit.bad_since", "value", *v.since))
		}
		f.Since = t
	}
	if *v.until != "" {
		t, err := parseSince(*v.until, c.Now())
		if err != nil {
			return f, errors.New(c.Msg.Text("cli.audit.bad_until", "value", *v.until))
		}
		f.Until = t
	}
	return f, nil
}

// parseSince accepts a duration ("90m", "24h", "7d"), an RFC 3339 time or a date.
func parseSince(s string, now time.Time) (time.Time, error) {
	if days, ok := strings.CutSuffix(s, "d"); ok {
		if n, err := strconv.Atoi(days); err == nil && n >= 0 {
			return now.Add(-time.Duration(n) * 24 * time.Hour), nil
		}
	}
	if d, err := time.ParseDuration(s); err == nil && d >= 0 {
		return now.Add(-d), nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("since %q: %w", s, err)
	}
	return t, nil
}

// load reads the entries of the log. It resolves the default path, reports a
// missing file and tells when the chain breaks, but still returns what it read.
func (c auditCmd) load(file string) ([]audit.Entry, int) {
	path := file
	if path == "" {
		res, err := c.resolve(nil)
		if err != nil {
			return nil, c.fail(err)
		}
		if path, err = c.auditPath(res.Config); err != nil {
			return nil, c.fail(err)
		}
	}
	var entries []audit.Entry
	rep, err := audit.Scan(path, func(e audit.Entry) { entries = append(entries, e) })
	if errors.Is(err, fs.ErrNotExist) {
		c.printf(c.Err, "cli.audit.missing", "path", path)
		return nil, ExitFail
	}
	if err != nil {
		return nil, c.fail(err)
	}
	if !rep.OK {
		c.printf(c.Err, "cli.audit.view_broken", "line", itoa(rep.BadLine))
	}
	return entries, ExitOK
}

// viewArgs is what the read-only views take from the command line.
type viewArgs struct {
	flags  viewFlags
	filter view.Filter
	cfg    view.Config
}

// viewSetup parses the shared flags. done is true when the command is over
// (help, a usage error or a bad value) and code is its exit code.
func (c auditCmd) viewSetup(name string, args []string, extra func(*flag.FlagSet)) (va viewArgs, done bool, code int) {
	fl := c.newFlags(name)
	va.flags = c.addViewFlags(fl)
	if extra != nil {
		extra(fl)
	}
	if done, code := c.parse(fl, args, "cli.usage.audit"); done {
		return va, true, code
	}
	if fl.NArg() > 0 {
		return va, true, c.usageError("cli.usage.audit", "")
	}
	var err error
	if va.filter, err = c.filter(va.flags); err != nil {
		return va, true, c.fail(err)
	}
	if va.cfg, err = view.DefaultConfig(); err != nil {
		return va, true, c.fail(err)
	}
	return va, false, ExitOK
}

// showArgs handles `audit show`.
func (c auditCmd) showArgs(ctx context.Context, args []string) int {
	var limit *int
	var follow *bool
	va, done, code := c.viewSetup("audit show", args, func(fl *flag.FlagSet) {
		limit = fl.Int("limit", -1, "")
		follow = fl.Bool("follow", false, "")
	})
	if done {
		return code
	}
	n := *limit
	if n < 0 {
		n = va.cfg.DefaultLimit
	}
	return c.show(ctx, *va.flags.file, va.filter, va.cfg, n, *follow)
}

func (c auditCmd) show(ctx context.Context, file string, f view.Filter, cfg view.Config, limit int, follow bool) int {
	layout := timeLayout()
	entries, code := c.load(file)
	if code != ExitOK {
		return code
	}
	for _, e := range view.Select(entries, f, layout, limit) {
		c.printEntry(e)
	}
	if !follow {
		return ExitOK
	}
	return c.follow(ctx, file, f, cfg, layout, len(entries))
}

// follow polls the log and prints entries that arrived since. It stops when
// the context ends. A log that shrinks is reported once and read again from
// its start, because that is what a truncation looks like.
func (c auditCmd) follow(ctx context.Context, file string, f view.Filter, cfg view.Config, layout string, seen int) int {
	for ctx.Err() == nil {
		c.Sleep(cfg.FollowPoll)
		entries, code := c.load(file)
		if code != ExitOK {
			return code
		}
		if len(entries) < seen {
			c.printf(c.Err, "cli.audit.follow_shrunk")
			seen = 0
		}
		for _, e := range view.Select(entries[seen:], f, layout, 0) {
			c.printEntry(e)
		}
		seen = len(entries)
	}
	return ExitOK
}

func (c auditCmd) printEntry(e audit.Entry) {
	mon := ""
	if e.Monitored {
		mon = c.Msg.Text("cli.audit.show_monitored")
	}
	c.printf(c.Out, "cli.audit.show_line", "time", e.Time, "event", e.Event, "verdict", e.Verdict, "rule", e.Rule, "tool", e.Tool, "session", e.Session, "monitored", mon)
}

// statsArgs handles `audit stats`.
func (c auditCmd) statsArgs(args []string) int {
	va, done, code := c.viewSetup("audit stats", args, nil)
	if done {
		return code
	}
	f, cfg := va.filter, va.cfg
	entries, code := c.load(*va.flags.file)
	if code != ExitOK {
		return code
	}
	s := view.Summarize(view.Select(entries, f, timeLayout(), 0), timeLayout(), cfg.BucketLayout)
	c.printf(c.Out, "cli.audit.stats_entries", "count", itoa(s.Entries))
	for _, n := range s.Verdicts {
		c.printf(c.Out, "cli.audit.stats_verdict", "name", n.Name, "count", itoa(n.N))
	}
	for _, n := range s.Rules {
		c.printf(c.Out, "cli.audit.stats_rule", "name", n.Name, "count", itoa(n.N))
	}
	for _, d := range s.Days {
		c.printf(c.Out, "cli.audit.stats_day", "day", d.Label, "total", itoa(d.Total), "ask", itoa(d.Ask), "rate", strconv.FormatFloat(d.Rate()*100, 'f', 1, 64))
	}
	return ExitOK
}

// exportArgs handles `audit export`.
func (c auditCmd) exportArgs(args []string) int {
	var format, out, anchors *string
	va, done, code := c.viewSetup("audit export", args, func(fl *flag.FlagSet) {
		format = fl.String("format", "", "")
		out = fl.String("out", "", "")
		anchors = fl.String("anchors", "", "")
	})
	if done {
		return code
	}
	f, cfg := va.filter, va.cfg
	if *out != "" {
		if *format != "" {
			return c.usageError("cli.usage.audit", c.Msg.Text("cli.audit.export_format_out"))
		}
		return c.exportBundle(*va.flags.file, *out, *anchors, f)
	}
	if *anchors != "" {
		return c.usageError("cli.usage.audit", c.Msg.Text("cli.audit.export_anchors_out"))
	}
	if *format == "" {
		*format = view.FormatJSON
	}
	entries, code := c.load(*va.flags.file)
	if code != ExitOK {
		return code
	}
	if err := view.Export(c.Out, *format, view.Select(entries, f, timeLayout(), 0), cfg, timeLayout()); err != nil {
		return c.fail(err)
	}
	return ExitOK
}

// timeLayout is the layout of the time field of an entry.
func timeLayout() string {
	cfg, err := audit.DefaultConfig()
	if err != nil {
		return time.RFC3339Nano
	}
	return cfg.TimeLayout
}
