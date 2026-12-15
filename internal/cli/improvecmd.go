package cli

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/improve"
	"github.com/lukassto/zaslon/internal/learn"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/toolclass"
	"github.com/lukassto/zaslon/internal/try"
	"github.com/lukassto/zaslon/internal/update"
	"github.com/lukassto/zaslon/internal/version"
)

// improveCmd is `zaslon improve`: it decides whether a finding is worth
// reporting upstream and prepares an anonymised report. Zaslon never sends
// anything. --open hands the prefilled URL to the browser after a yes on the
// terminal, and the person still has to submit the form.
type improveCmd struct{ shared }

func (c improveCmd) Run(_ context.Context, args []string) int {
	fs := c.newFlags("improve")
	missed := fs.String("missed", "", "")
	dry := fs.Bool("dry-run", false, "")
	open := fs.Bool("open", false, "")
	file := fs.String("file", "", "")
	if done, code := c.parse(fs, args, "cli.usage.improve"); done {
		return code
	}
	if fs.NArg() > 0 || (*dry && *open) {
		return c.usageError("cli.usage.improve", "")
	}
	res, err := c.resolve(nil)
	if err != nil {
		return c.fail(err)
	}
	if *open && c.refuseAgent("improve", res.Config) {
		return ExitFail
	}
	return c.report(res.Config, *missed, *file, *open)
}

func (c improveCmd) report(cfg config.Config, missed, file string, open bool) int {
	cands, ic, code := c.candidates(cfg, missed, file)
	switch {
	case code != ExitOK:
		return code
	case len(cands) > 0:
		return c.present(cands, ic, open)
	case missed == "": // a named command already got its own answer
		c.printf(c.Out, "cli.improve.none")
	}
	return ExitOK
}

func (c improveCmd) candidates(cfg config.Config, missed, file string) ([]improve.Candidate, improve.Config, int) {
	uc, err := update.DefaultConfig()
	if err != nil {
		return nil, improve.Config{}, c.fail(err)
	}
	ic, err := improve.DefaultConfig(uc.Repository)
	if err != nil {
		return nil, ic, c.fail(err)
	}
	ac, err := c.approvalConfig()
	if err != nil {
		return nil, ic, c.fail(err)
	}
	known, err := c.knownShapes(ac)
	if err != nil {
		return nil, ic, c.fail(err)
	}
	hide := c.hideTerms()
	if missed != "" {
		cand, err := c.missedCandidate(cfg, ac, missed, known, hide)
		if err != nil {
			return c.improveError(ic, err)
		}
		return []improve.Candidate{cand}, ic, ExitOK
	}
	lc, err := learn.DefaultConfig()
	if err != nil {
		return nil, ic, c.fail(err)
	}
	entries, code := c.readLog(cfg, file)
	if code != ExitOK {
		return nil, ic, code
	}
	groups := learn.Tally(entries, lc, ac, c.Now())
	ev := make([]improve.Evidence, 0, len(groups))
	for _, g := range groups {
		if g.Rule == toolclass.RuleUnknownTool {
			continue // an unlisted tool is classified with `learn`, it is no false alarm of a rule
		}
		hide = append(hide, filepath.Base(g.Project))
		ev = append(ev, improve.Evidence{Rule: g.Rule, Shape: g.Shape, Ran: g.Ran, Days: g.Days, Tainted: g.Tainted})
	}
	th := improve.Threshold{MinCount: lc.Improve.MinCount, MinDistinctDays: lc.Improve.MinDistinctDays}
	return improve.Candidates(ev, th, known, hide), ic, ExitOK
}

// improveError reports why a missed command is not a candidate. These are
// answers, not failures of the command.
func (c improveCmd) improveError(ic improve.Config, err error) ([]improve.Candidate, improve.Config, int) {
	switch {
	case errors.Is(err, improve.ErrKnown):
		c.printf(c.Out, "cli.improve.known")
	case errors.Is(err, improve.ErrStopped):
		c.printf(c.Out, "cli.improve.stopped")
	case errors.Is(err, improve.ErrNotShapeable):
		c.printf(c.Out, "cli.improve.no_shape")
	default:
		return nil, ic, c.fail(err)
	}
	return nil, ic, ExitOK
}

// hideTerms are the words that identify this person or machine.
func (c improveCmd) hideTerms() []string {
	terms := []string{filepath.Base(c.Platform.Home), filepath.Base(c.projectDir())}
	if u := c.Getenv("USER"); u != "" {
		terms = append(terms, u)
	}
	return terms
}

// missedCandidate evaluates the command the person flagged. A command that
// Zaslon already stops is not a miss.
func (c improveCmd) missedCandidate(cfg config.Config, ac approval.Config, command string, known improve.Known, hide []string) (improve.Candidate, error) {
	judge, err := c.engine(cfg, false)
	if err != nil {
		return improve.Candidate{}, err
	}
	call := app.BuildCall(hook.Input{HookEventName: hook.EventPreToolUse, ToolName: "Bash", ToolInput: map[string]any{"command": command}, Cwd: c.Platform.Cwd, SessionID: "improve"},
		app.CallContext{Home: c.Platform.Home, ProjectDir: c.projectDir()})
	d := judge.Evaluate(call, taint.State{})
	return improve.Missed(approval.NewShaper(ac), command, d.Verdict != policy.Allow, known, hide)
}

// knownShapes indexes the embedded public corpus: every Bash scenario,
// including the documented known gaps, by its anonymised shape.
func (c improveCmd) knownShapes(ac approval.Config) (improve.Known, error) {
	scenarios, err := try.Default()
	if err != nil {
		return nil, err
	}
	shaper := approval.NewShaper(ac)
	set := map[string]bool{}
	for _, s := range scenarios {
		if shape, ok := shaper.Shape(approval.Call{Tool: s.Tool, Command: s.Command}); ok {
			set[improve.Anonymise(shape, nil)] = true
		}
	}
	return func(shape string) bool { return set[shape] }, nil
}

// present prints every report in full. With open set it then offers the URL
// to the browser, one report at a time.
func (c improveCmd) present(cands []improve.Candidate, ic improve.Config, open bool) int {
	c.printf(c.Out, "cli.improve.preview_header")
	for i, cand := range cands {
		r := improve.Report{Candidate: cand, Version: version.Version, OS: c.Platform.GOOS}
		c.printf(c.Out, "cli.improve.item", "n", strconv.Itoa(i+1))
		c.line(c.Out, r.Markdown(ic))
		link, err := r.URL(ic)
		if err != nil {
			c.printf(c.Out, "cli.improve.no_url", "error", err.Error())
			continue
		}
		c.printf(c.Out, "cli.improve.url", "url", link)
		if open && !c.openURL(link) {
			return ExitFail
		}
	}
	if !open {
		c.printf(c.Out, "cli.improve.footer")
	}
	return ExitOK
}

func (c improveCmd) openURL(link string) bool {
	if c.OpenURL == nil {
		c.printf(c.Err, "cli.improve.no_browser")
		return false
	}
	if !c.ttyAnswer("improve", "cli.improve.confirm_open") {
		return false
	}
	if err := c.OpenURL(link); err != nil {
		c.fail(err)
		return false
	}
	return true
}
