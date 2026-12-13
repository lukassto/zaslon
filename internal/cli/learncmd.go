package cli

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/learn"
)

// learnCmd is `zaslon learn`: read-only analysis of the audit log. It only
// suggests. `--apply ID` is the one way to act on a suggestion, and it goes
// through the same terminal confirmation as `zaslon allow`, or through the
// channel of an approval client, see learnui.go.
type learnCmd struct{ shared }

// learnOpts are the flags of `learn`.
type learnOpts struct {
	apply, file, format, dismiss, undismiss string
	match, list, uiConfirmed                bool
	hide                                    time.Duration
	graceFd                                 int
}

// json says the output is a JSON document.
func (o learnOpts) json() bool { return o.format == formatJSON }

// parseOpts reads and checks the flags. When done is true the command ends
// with code, for example after `-h`.
func (c learnCmd) parseOpts(args []string) (o learnOpts, done bool, code int) {
	fs := c.newFlags("learn")
	suggest := fs.Bool("suggest", false, "")
	fs.BoolVar(&o.match, "match", false, "")
	fs.BoolVar(&o.list, "list", false, "")
	fs.BoolVar(&o.uiConfirmed, "ui-confirmed", false, "")
	fs.IntVar(&o.graceFd, "grace-fd", 0, "")
	fs.StringVar(&o.dismiss, "dismiss", "", "")
	fs.StringVar(&o.undismiss, "undismiss", "", "")
	fs.DurationVar(&o.hide, "for", 0, "")
	fs.StringVar(&o.apply, "apply", "", "")
	fs.StringVar(&o.file, "file", "", "")
	fs.StringVar(&o.format, "format", formatText, "")
	if done, code := c.parse(fs, args, "cli.usage.learn"); done {
		return o, true, code
	}
	if !o.validModes(*suggest, fs.NArg()) {
		return o, true, c.usageError("cli.usage.learn", "")
	}
	if o.format != formatText && o.format != formatAllowExact && o.format != formatJSON {
		c.printf(c.Err, "cli.learn.bad_format", "format", o.format)
		return o, true, ExitFail
	}
	return o, false, ExitOK
}

// validModes checks that at most one action is named and that each flag has
// the action and the format it belongs to.
func (o learnOpts) validModes(suggest bool, args int) bool {
	actions := 0
	for _, on := range []bool{suggest, o.match, o.list, o.apply != "", o.dismiss != "", o.undismiss != ""} {
		if on {
			actions++
		}
	}
	switch {
	case args > 0 || actions > 1:
		return false
	case o.uiConfirmed && o.apply == "", o.hide != 0 && o.dismiss == "":
		return false
	case (o.match || o.list) && !o.json():
		return false
	case o.apply != "" && o.json() && !o.uiConfirmed:
		return false // the terminal question cannot be part of a JSON document
	case (o.apply != "" || o.dismiss != "" || o.undismiss != "") && o.format == formatAllowExact:
		return false
	case o.uiConfirmed && !o.json(), o.graceFd != 0 && !o.uiConfirmed, o.graceFd < 0:
		return false
	}
	return true
}

func (c learnCmd) Run(_ context.Context, args []string) int {
	o, done, code := c.parseOpts(args)
	if done {
		return code
	}
	res, err := c.resolve(nil)
	if err != nil {
		return c.failJSON(o, learn.CodeInternal, err)
	}
	if o.match {
		return c.match(res.Config, o)
	}
	an, code := c.analyse(res.Config, o)
	if code != ExitOK {
		return code
	}
	switch {
	case o.uiConfirmed:
		return c.applyUI(res.Config, o, an)
	case o.dismiss != "" || o.undismiss != "":
		return c.dismissCmd(res.Config, o, an)
	case o.list:
		return c.listJSON(res.Config, an)
	case o.apply != "":
		if c.refuseAgent("learn", res.Config) {
			return ExitFail
		}
		return c.applySuggestion(res.Config, an.ac, an.result, o.apply)
	case o.json():
		return c.suggestJSON(res.Config, an)
	case o.format == formatAllowExact:
		return c.showSnippets(an.result)
	}
	return c.showSuggestions(an.result, an.lc)
}

// analysis is the outcome of reading the log.
type analysis struct {
	lc     learn.Config
	ac     approval.Config
	result learn.Result
	// entries is the log as read, for the facts that only the log can prove.
	entries []audit.Entry
}

// analyse reads the audit log and builds the suggestions.
func (c learnCmd) analyse(cfg config.Config, o learnOpts) (analysis, int) {
	lc, err := learn.DefaultConfig()
	if err != nil {
		return analysis{}, c.failJSON(o, learn.CodeInternal, err)
	}
	ac, err := c.approvalConfig()
	if err != nil {
		return analysis{}, c.failJSON(o, learn.CodeInternal, err)
	}
	entries, code := c.readLogFor(cfg, o)
	if code != ExitOK {
		return analysis{}, code
	}
	groups := learn.Tally(entries, lc, ac, c.Now())
	return analysis{lc, ac, learn.Suggest(groups, lc, ac), entries}, ExitOK
}

// readLog returns every entry of the audit log. A missing log is an error:
// learning from nothing must not look like "nothing to learn".
func (c shared) readLog(cfg config.Config, file string) ([]audit.Entry, int) {
	path := file
	if path == "" {
		p, err := c.auditPath(cfg)
		if err != nil {
			return nil, c.fail(err)
		}
		path = p
	}
	var entries []audit.Entry
	_, err := audit.Scan(path, func(e audit.Entry) { entries = append(entries, e) })
	if errors.Is(err, fs.ErrNotExist) {
		c.printf(c.Err, "cli.audit.missing", "path", path)
		return nil, ExitFail
	}
	if err != nil {
		return nil, c.fail(err)
	}
	return entries, ExitOK
}

func (c learnCmd) showSuggestions(r learn.Result, lc learn.Config) int {
	if len(r.Suggestions) == 0 {
		c.printf(c.Out, "cli.learn.none", "count", itoa(lc.MinCount), "days", itoa(lc.MinDistinctDays))
	}
	for _, s := range r.Suggestions {
		if s.Class != "" {
			c.printf(c.Out, "cli.learn.suggestion_class", "id", s.ID, "tool", learn.ToolOf(s.Shape), "class", s.Class, "stand_in", c.standIn(s.Class), "project", s.Project,
				"ran", itoa(s.Ran), "days", itoa(s.Days), "first", day(s.First), "last", day(s.Last))
			continue
		}
		c.printf(c.Out, "cli.learn.suggestion", "id", s.ID, "rule", s.Scope.Value, "project", s.Project, "shape", s.Shape,
			"ran", itoa(s.Ran), "days", itoa(s.Days), "first", day(s.First), "last", day(s.Last), "ttl", s.TTL.String())
	}
	for _, h := range r.Held {
		c.printf(c.Out, heldKey(h.Reason), "rule", h.Rule, "project", h.Project, "shape", h.Shape,
			"ran", itoa(h.Ran), "days", itoa(h.Days), "count", itoa(lc.MinCount), "mindays", itoa(lc.MinDistinctDays))
	}
	if len(r.Suggestions) > 0 || len(r.Held) > 0 {
		c.printf(c.Out, "cli.learn.footer")
	}
	return ExitOK
}

// Output formats of `learn --suggest`.
const (
	formatText       = "text"
	formatAllowExact = "allow-exact"
	formatJSON       = "json"
)

// showSnippets prints the suggestions as allow_exact rules of the user policy.
// A shape with a placeholder has no exact form and is named in a comment.
func (c learnCmd) showSnippets(r learn.Result) int {
	c.printf(c.Out, "cli.learn.snippet_header")
	for _, s := range r.Suggestions {
		if text, ok := learn.Snippet(s, c.Now()); ok {
			c.line(c.Out, text)
			continue
		}
		c.printf(c.Out, "cli.learn.snippet_skipped", "id", s.ID, "rule", s.Scope.Value, "shape", s.Shape)
	}
	return ExitOK
}

func day(t time.Time) string { return t.UTC().Format(time.DateOnly) }

func (c learnCmd) applySuggestion(cfg config.Config, ac approval.Config, r learn.Result, id string) int {
	i := slices.IndexFunc(r.Suggestions, func(s learn.Suggestion) bool { return s.ID == id })
	if i < 0 {
		c.printf(c.Err, "cli.learn.unknown", "id", id)
		return ExitFail
	}
	s := r.Suggestions[i]
	if s.Class != "" {
		return c.applyClass(cfg, s)
	}
	store, err := c.approvalStore(cfg, ac)
	if err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.allow.preview", "scope", s.Scope.Kind+" "+s.Scope.Value, "shape", s.Shape, "project", s.Project, "expires", s.TTL.String())
	if !c.ttyWeakenFor("learn", c.Msg.Text("cli.presence.text.learn", "shape", s.Shape), "cli.allow.confirm") {
		return ExitFail
	}
	a, err := store.Add(approval.NewApproval{Scope: s.Scope, Shape: s.Shape, Project: approval.Project{Path: s.Project}, TTL: s.TTL}, c.Now())
	if err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.allow.created", "id", a.ID, "expires", a.Expires)
	return ExitOK
}

// heldKey maps the reason a pattern was held back to its message.
func heldKey(reason string) string {
	switch reason {
	case learn.HeldDays:
		return "cli.learn.held_days"
	case learn.HeldTainted:
		return "cli.learn.held_tainted"
	case learn.HeldVaries:
		return "cli.learn.held_varies"
	case learn.HeldUnfit:
		return "cli.learn.held_unfit"
	}
	return "cli.learn.held_count"
}
