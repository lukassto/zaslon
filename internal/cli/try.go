package cli

import (
	"context"
	"errors"
	"strings"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/try"
)

// errNoEngine is returned when the binary was built without a policy engine.
var errNoEngine = errors.New("no policy engine is built into this binary")

// tryCmd is `zaslon try`: a safe tour of what Zaslon stops and allows, and
// `zaslon try --setup DIR`, which prepares a sandbox for a live test.
type tryCmd struct{ shared }

type tryFlags struct {
	json, yes    bool
	group, taint string
	setup        string
}

func (c tryCmd) Run(ctx context.Context, args []string) int {
	fs := c.newFlags("try")
	var f tryFlags
	fs.BoolVar(&f.json, "json", false, "")
	fs.BoolVar(&f.yes, "yes", false, "")
	fs.StringVar(&f.group, "group", "", "")
	fs.StringVar(&f.taint, "taint", "none", "")
	fs.StringVar(&f.setup, "setup", "", "")
	if done, code := c.parse(fs, args, "cli.usage.try"); done {
		return code
	}
	if fs.NArg() > 0 {
		return c.usageError("cli.usage.try", "")
	}
	if f.setup != "" {
		return c.trySetup(ctx, f)
	}
	return c.tryReport(f)
}

// tryOptions validates the flags of the report.
func (c tryCmd) tryOptions(f tryFlags) (try.Options, int) {
	o := try.Options{Taint: f.taint}
	if f.taint != "none" && f.taint != "untrusted" {
		return o, c.usageError("cli.usage.try", c.Msg.Text("cli.try.bad_taint", "value", f.taint))
	}
	if f.group != "" {
		g := try.Group(f.group)
		if !g.Valid() {
			return o, c.usageError("cli.usage.try", c.Msg.Text("cli.try.bad_group", "value", f.group))
		}
		o.Groups = []try.Group{g}
	}
	return o, 0
}

func (c tryCmd) tryReport(f tryFlags) int {
	o, code := c.tryOptions(f)
	if code != 0 {
		return code
	}
	list, err := try.Default()
	if err != nil {
		return c.fail(err)
	}
	ev, err := c.tryEvaluator()
	if err != nil {
		return c.fail(err)
	}
	rep := try.Run(ev, list, o)
	if f.json {
		b, err := rep.JSON()
		if err != nil {
			return c.fail(err)
		}
		_, _ = c.Out.Write(b)
	} else {
		c.renderTry(rep)
	}
	if !rep.OK {
		return ExitFail
	}
	return ExitOK
}

// tryEvaluator builds the engine the way `zaslon explain` does, from the
// built-in defaults and an empty file system, so the verdicts do not depend
// on the person's configuration, policy files or machine.
func (c tryCmd) tryEvaluator() (try.Evaluator, error) {
	judge, err := c.tryJudge()
	if err != nil {
		return nil, err
	}
	return tryEvaluator{judge: judge}, nil
}

func (c tryCmd) tryJudge() (app.Judge, error) {
	return c.engineOrError(EngineInput{Config: c.defaults(), Home: try.Home, FS: try.SyntheticFS{}})
}

// tryEvaluator maps a scenario call to a policy call with the same builder
// the hook uses and asks the judge. Nothing is executed.
type tryEvaluator struct{ judge app.Judge }

func (e tryEvaluator) Evaluate(c try.Call) try.Outcome {
	call := app.BuildCall(
		hook.Input{HookEventName: hook.EventPreToolUse, ToolName: c.Tool, ToolInput: c.Input, Cwd: try.Project, SessionID: "try"},
		app.CallContext{Home: try.Home, ProjectDir: try.Project})
	d := e.judge.Evaluate(call, tryTaint(c.Taint))
	return try.Outcome{Verdict: string(d.Verdict), Rule: d.RuleID, Reason: d.Reason}
}

func tryTaint(level string) taint.State {
	st, _ := taintState(level)
	return st
}

// engineOrError calls the engine factory, which is missing in a build without a policy.
func (s shared) engineOrError(in EngineInput) (app.Judge, error) {
	if s.Engine == nil {
		return nil, errNoEngine
	}
	return s.Engine(in)
}

// oneLine shows a multi-line command on one line.
func oneLine(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), "\n", ` \n `)
}
