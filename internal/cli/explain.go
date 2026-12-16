package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/shell"
	"github.com/lukassto/zaslon/internal/taint"
)

// explainCmd is `zaslon explain "<command>"` and
// `zaslon explain --tool T --path P`: it asks the engine why a call gets its
// verdict and prints the shell analysis, every rule step and the verdict.
type explainCmd struct{ shared }

type explainFlags struct {
	tool, path, url, pattern, inputJSON, taint, session, cwd string
	all, json                                                bool
}

func (c explainCmd) Run(ctx context.Context, args []string) int {
	fs := c.newFlags("explain")
	var f explainFlags
	fs.StringVar(&f.tool, "tool", "", "")
	fs.StringVar(&f.path, "path", "", "")
	fs.StringVar(&f.url, "url", "", "")
	fs.StringVar(&f.pattern, "pattern", "", "")
	fs.StringVar(&f.inputJSON, "input-json", "", "")
	fs.StringVar(&f.taint, "taint", "none", "")
	fs.StringVar(&f.session, "session", "", "")
	fs.StringVar(&f.cwd, "cwd", "", "")
	fs.BoolVar(&f.all, "all", false, "")
	fs.BoolVar(&f.json, "json", false, "")
	if done, code := c.parse(fs, args, "cli.usage.explain"); done {
		return code
	}
	input, tool, ok := c.explainInput(f, fs.Args())
	if !ok {
		return c.usageError("cli.usage.explain", "")
	}
	if f.inputJSON != "" {
		var err error
		if input, err = parseInputJSON(f.inputJSON); err != nil {
			return c.usageError("cli.usage.explain", c.Msg.Text("cli.explain.bad_input_json", "detail", err.Error()))
		}
	}
	st, ok := taintState(f.taint)
	if !ok {
		return c.usageError("cli.usage.explain", c.Msg.Text("cli.explain.bad_taint", "value", f.taint))
	}
	res, err := c.resolve(nil)
	if err != nil {
		return c.fail(err)
	}
	judge, err := c.engine(res.Config, false)
	if err != nil {
		return c.fail(err)
	}
	cwd, project := c.Platform.Cwd, c.projectDir()
	if f.cwd != "" {
		// The call is placed in the directory: it is the working directory and
		// the project directory, the two places a rule scope looks at.
		if cwd = f.cwd; !filepath.IsAbs(cwd) {
			cwd = filepath.Join(c.Platform.Cwd, cwd)
		}
		project = filepath.Clean(cwd)
	}
	call := app.BuildCall(hook.Input{HookEventName: hook.EventPreToolUse, ToolName: tool, ToolInput: input, Cwd: cwd, SessionID: explainSession(f.session)},
		app.CallContext{Home: c.Platform.Home, ProjectDir: project})
	d := judge.Explain(call, st)
	if f.json {
		// Only the document goes to standard output: the shell analysis is text for
		// a person and would make the output invalid JSON.
		return c.jsonOut(explainOut{Schema: 1, Verdict: string(d.Verdict), Rule: d.RuleID, Reason: d.Reason, Message: d.Message}, ExitOK)
	}
	an := c.analyse(call)
	c.printDecision(d, f.all)
	c.explainRelease(res.Config, judge, call, d, st)
	c.explainRedirect(judge, res.Config, call, d, st)
	c.printBlast(ctx, res.Config, d, call, an)
	if f.session != "" {
		c.explainProvenance(res, call, st, d)
	}
	if mon, err := monitorFor(res, judge); err == nil && mon.Observes(d) {
		c.printf(c.Out, "cli.explain.monitored")
	}
	return ExitOK
}

// explainOut is the document of `zaslon explain --json`: the verdict and why,
// for a client that judges a draft policy.
type explainOut struct {
	Schema  int    `json:"schema"`
	Verdict string `json:"verdict"`
	Rule    string `json:"rule"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

// explainInput builds the tool input from the flags or the positional command.
func (c explainCmd) explainInput(f explainFlags, rest []string) (map[string]any, string, bool) {
	switch {
	case f.tool == "" && len(rest) == 1 && f.path == "" && f.url == "" && f.inputJSON == "":
		return map[string]any{"command": rest[0]}, "Bash", true
	case f.tool == "" || len(rest) > 0:
		return nil, "", false
	case f.inputJSON != "":
		// The JSON is the whole input: another input flag would say it twice.
		return nil, f.tool, f.path == "" && f.url == "" && f.pattern == ""
	}
	in := map[string]any{}
	set := func(k, v string) {
		if v != "" {
			in[k] = v
		}
	}
	set(pathField(f.tool), f.path)
	set("url", f.url)
	set("pattern", f.pattern)
	return in, f.tool, true
}

// parseInputJSON reads the whole tool input from the value of --input-json.
func parseInputJSON(raw string) (map[string]any, error) {
	var in map[string]any
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	if in == nil {
		return nil, errors.New("null is no object")
	}
	return in, nil
}

// pathField names the input field that holds the path of a tool.
func pathField(tool string) string {
	switch tool {
	case "NotebookEdit":
		return "notebook_path"
	case "Grep", "Glob":
		return "path"
	}
	return "file_path"
}

// taintState maps the --taint flag to a state.
func taintState(name string) (taint.State, bool) {
	switch name {
	case "none":
		return taint.State{}, true
	case "semi":
		return taint.State{Tainted: true, Tier: taint.TierSemi}, true
	case "untrusted":
		return taint.State{Tainted: true, Tier: taint.TierUntrusted}, true
	}
	return taint.State{}, false
}

func (c explainCmd) printAnalysis(a shell.Analysis) {
	c.printf(c.Out, "cli.explain.analysis", "commands", strconv.Itoa(len(a.Commands)), "dynamic", strconv.FormatBool(a.Dynamic))
	for _, cmd := range a.Commands {
		name := cmd.Name
		if name == "" {
			name = c.Msg.Text("cli.explain.unresolved")
		}
		c.printf(c.Out, "cli.explain.command", "name", name, "wrappers", strings.Join(cmd.Wrappers, " > "), "args", strconv.Itoa(len(cmd.Args)))
	}
	for _, n := range a.Notes {
		c.printf(c.Out, "cli.explain.note", "note", n)
	}
}

// printDecision prints the rule steps and the verdict. The engine reports
// every rule it tried, which is hundreds of lines, so unmatched steps are
// summarised unless all is set.
func (c explainCmd) printDecision(d policy.Decision, all bool) {
	unmatched := 0
	for _, st := range d.Trace {
		switch {
		case st.Matched:
			c.printf(c.Out, "cli.explain.step_match", "rule", st.RuleID, "verdict", string(st.Verdict), "why", st.Why)
		case all:
			c.printf(c.Out, "cli.explain.step_no_match", "rule", st.RuleID, "why", st.Why)
		default:
			unmatched++
		}
	}
	if unmatched > 0 {
		c.printf(c.Out, "cli.explain.unmatched", "count", strconv.Itoa(unmatched))
	}
	c.printf(c.Out, "cli.explain.verdict", "verdict", string(d.Verdict), "rule", d.RuleID)
	c.printFacts(d.Facts)
	c.printTexts(d)
}

// printTexts prints the texts of the deciding rule that it has.
func (c explainCmd) printTexts(d policy.Decision) {
	if d.Intent != "" {
		c.printf(c.Out, "cli.explain.intent", "intent", d.Intent)
	}
	if d.Reason != "" {
		c.printf(c.Out, "cli.explain.reason", "reason", d.Reason)
	}
	if d.Message != "" {
		c.printf(c.Out, "cli.explain.message", "message", d.Message)
	}
	if d.FixSuggestion != "" {
		c.printf(c.Out, "cli.explain.fix", "fix", d.FixSuggestion)
	}
	if d.Alternative != "" {
		c.printf(c.Out, "cli.explain.alternative", "alternative", d.Alternative)
	}
}

// printBlast prints the blast radius line the hook would add to the reason. It
// uses the same measurement and the same limits, so explain shows what the
// person would see.
func (c explainCmd) printBlast(ctx context.Context, cfg config.Config, d policy.Decision, call policy.Call, an shell.Analysis) {
	if d.Blast == "" || (d.Verdict != policy.Ask && d.Verdict != policy.Deny) {
		return
	}
	if line := c.newBlast(cfg).Line(ctx, d.Blast, call, an); line != "" {
		c.printf(c.Out, "cli.explain.blast", "line", hook.Sanitize(line, 0))
	}
}

// analyse prints the shell analysis of a command call and returns it. Other
// tools have an empty analysis.
func (c explainCmd) analyse(call policy.Call) shell.Analysis {
	if call.Command == "" {
		return shell.Analysis{}
	}
	an := shell.Analyze(call.Command)
	c.printAnalysis(an)
	return an
}

// printFacts prints the context facts the deciding rule tested.
func (c explainCmd) printFacts(facts []policy.ContextFact) {
	for _, f := range facts {
		if !f.Known {
			c.printf(c.Out, "cli.explain.context_unknown", "name", f.Name)
			continue
		}
		c.printf(c.Out, "cli.explain.context_fact", "name", f.Name, "value", f.Value, "detail", f.Detail)
	}
}
