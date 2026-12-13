package policy

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/fakesecret"
	"github.com/lukassto/zaslon/internal/slashpath"
)

// checkExamples runs the inline examples of a rule against that rule alone
// and returns the first failure.
func (e *Engine) checkExamples(r Rule, spec *RuleSpec) error {
	res, err := e.runExamples(r, spec)
	if err != nil {
		return err
	}
	for _, x := range res {
		if x.Pass {
			continue
		}
		if x.Kind == ExampleMatch {
			return fmt.Errorf("policy: rule %s: match example %q does not match", spec.ID, x.Input)
		}
		return fmt.Errorf("policy: rule %s: not_match example %q matches", spec.ID, x.Input)
	}
	return nil
}

// runExamples runs every example of a rule and reports each one. A rule needs
// at least one match and one not_match example, and no more than the limit.
//
// Plain examples judge the shape of the command and ignore a scope and an
// agent gate. The in_cwd groups run with their working directory and the whole
// rule, scope included. The in_agent groups run as a stated agent with the
// gate in force. A rule with a scope or a gate must show both sides of it in
// those groups.
func (e *Engine) runExamples(r Rule, spec *RuleSpec) ([]ExampleResult, error) {
	ex := spec.Examples
	if len(ex.Match) == 0 || len(ex.NotMatch) == 0 {
		return nil, fmt.Errorf("policy: rule %s needs at least one match and one not_match example", spec.ID)
	}
	total := len(ex.Match) + len(ex.NotMatch)
	for _, g := range ex.InCwd {
		total += len(g.Match) + len(g.NotMatch)
	}
	for _, g := range ex.InAgent {
		total += len(g.Match) + len(g.NotMatch)
	}
	if total > e.cfg.Limits.MaxExamplesPerRule {
		return nil, fmt.Errorf("policy: rule %s has more than %d examples", spec.ID, e.cfg.Limits.MaxExamplesPerRule)
	}
	if err := checkPlaceholders(ex); err != nil {
		return nil, fmt.Errorf("policy: rule %s: %w", spec.ID, err)
	}
	res := make([]ExampleResult, 0, total)
	for _, in := range ex.Match {
		res = append(res, ExampleResult{Kind: ExampleMatch, Input: in, Pass: e.ruleFires(r, in)})
	}
	for _, in := range ex.NotMatch {
		res = append(res, ExampleResult{Kind: ExampleNotMatch, Input: in, Pass: !e.ruleFires(r, in)})
	}
	cwdRes, exercised, err := e.runCwdExamples(r, spec)
	if err != nil {
		return nil, err
	}
	res = append(res, cwdRes...)
	agentRes, agentExercised, err := e.runAgentExamples(r, spec)
	if err != nil {
		return nil, err
	}
	res = append(res, agentRes...)
	// A failing example is the better report, so the scope checks come last.
	sr, scoped := r.(*scopedRule)
	if scoped && len(sr.scopes) > 0 && !exercised && allPass(res) {
		return nil, fmt.Errorf("policy: rule %s has a scope that its examples never exercise: add in_cwd examples with a match "+
			"that fires inside the scope and a not_match outside it that the rule would match without the scope", spec.ID)
	}
	if scoped && sr.agent != nil && !agentExercised && allPass(res) {
		return nil, fmt.Errorf("policy: rule %s has an agent gate that its examples never exercise: add in_agent examples with a match "+
			"that fires for an agent the gate lets in and a not_match for one it keeps out that the rule would match without the gate", spec.ID)
	}
	return res, nil
}

func allPass(res []ExampleResult) bool {
	for _, x := range res {
		if !x.Pass {
			return false
		}
	}
	return true
}

// runCwdExamples runs the in_cwd groups. It also says whether the examples
// exercise the scope of the rule: a match example that fires inside it, and a
// not_match example that the rule would match without its scope but that stays
// quiet outside it. Otherwise a scope could be wrong and nothing would notice.
func (e *Engine) runCwdExamples(r Rule, spec *RuleSpec) (res []ExampleResult, exercised bool, err error) {
	var inside, outside bool
	for _, g := range spec.Examples.InCwd {
		cwd := e.exampleCwd(g.Cwd)
		if g.Cwd == "" || !slashpath.Rooted(cwd) {
			return nil, false, fmt.Errorf("policy: rule %s: in_cwd needs an absolute cwd or one that starts with ~, got %q", spec.ID, g.Cwd)
		}
		if len(g.Match)+len(g.NotMatch) == 0 {
			return nil, false, fmt.Errorf("policy: rule %s: the in_cwd group for %s has no examples", spec.ID, g.Cwd)
		}
		for _, in := range g.Match {
			fires := e.ruleFiresIn(r, in, cwd, true)
			inside = inside || fires
			res = append(res, ExampleResult{Kind: ExampleMatch, Input: cwdLabel(in, g.Cwd), Pass: fires})
		}
		for _, in := range g.NotMatch {
			fires := e.ruleFiresIn(r, in, cwd, true)
			outside = outside || (!fires && e.ruleFiresIn(r, in, cwd, false))
			res = append(res, ExampleResult{Kind: ExampleNotMatch, Input: cwdLabel(in, g.Cwd), Pass: !fires})
		}
	}
	return res, inside && outside, nil
}

// runAgentExamples runs the in_agent groups. It also says whether they exercise
// the gate: a match example that fires for an agent the gate lets in, and a
// not_match example that the rule would match without the gate but that stays
// quiet for the agent of its group.
func (e *Engine) runAgentExamples(r Rule, spec *RuleSpec) (res []ExampleResult, exercised bool, err error) {
	var inside, outside bool
	for _, g := range spec.Examples.InAgent {
		if g.Agent != agentMain && g.Agent != agentSubagent {
			return nil, false, fmt.Errorf("policy: rule %s: in_agent needs agent %s or %s, got %q", spec.ID, agentMain, agentSubagent, g.Agent)
		}
		if len(g.Match)+len(g.NotMatch) == 0 {
			return nil, false, fmt.Errorf("policy: rule %s: the in_agent group for %s has no examples", spec.ID, agentLabel(g))
		}
		for _, in := range g.Match {
			fires := e.ruleFiresAs(r, in, g, true)
			inside = inside || fires
			res = append(res, ExampleResult{Kind: ExampleMatch, Input: in + " [" + agentLabel(g) + "]", Pass: fires})
		}
		for _, in := range g.NotMatch {
			fires := e.ruleFiresAs(r, in, g, true)
			outside = outside || (!fires && e.ruleFiresAs(r, in, g, false))
			res = append(res, ExampleResult{Kind: ExampleNotMatch, Input: in + " [" + agentLabel(g) + "]", Pass: !fires})
		}
	}
	return res, inside && outside, nil
}

func agentLabel(g AgentExamples) string {
	if g.Type == "" {
		return g.Agent
	}
	return g.Agent + " " + g.Type
}

func cwdLabel(input, cwd string) string { return input + " [cwd " + cwd + "]" }

// exampleCwd expands a leading ~ with the home directory of the example
// environment.
func (e *Engine) exampleCwd(cwd string) string {
	if cwd == "~" || strings.HasPrefix(cwd, "~/") {
		return e.cfg.ExampleEnv.Home + cwd[1:]
	}
	return cwd
}

// exampleRule returns the rule as an example sees it: without an expiry, with
// its scope only when scoped is set and with its agent gate only when gated is
// set.
func exampleRule(r Rule, scoped, gated bool) Rule {
	sr, isScoped := r.(*scopedRule)
	inner := r
	if isScoped {
		inner = sr.Rule
	}
	if x, ok := inner.(interface{ forExamples() Rule }); ok {
		inner = x.forExamples()
	}
	if !isScoped || (!scoped && !gated) {
		return inner
	}
	out := &scopedRule{Rule: inner}
	if scoped {
		out.scopes = sr.scopes
	}
	if gated {
		out.agent = sr.agent
	}
	return out
}

// ruleFires reports whether the rule matches any unit of the example call. A
// scope is left out: the example judges the shape of the command.
func (e *Engine) ruleFires(r Rule, input string) bool {
	return e.fires(exampleRule(r, false, false), e.exampleCall(input), false)
}

// ruleFiresAs is ruleFires for a call of the agent of the group. With gated
// the agent gate of the rule applies, scope stays out.
func (e *Engine) ruleFiresAs(r Rule, input string, g AgentExamples, gated bool) bool {
	c := e.exampleCall(input)
	c.AgentType = g.Type
	if g.Agent == agentSubagent {
		c.AgentID = exampleAgentID
	}
	return e.fires(exampleRule(r, false, gated), c, true)
}

// exampleAgentID is the agent id of a subagent example. Only its presence counts.
const exampleAgentID = "example-agent"

// ruleFiresIn is ruleFires for a call in the working directory cwd, which is
// also its project directory. With scoped the scope of the rule applies.
func (e *Engine) ruleFiresIn(r Rule, input, cwd string, scoped bool) bool {
	c := e.exampleCall(input)
	c.Cwd, c.ProjectDir = cwd, cwd
	return e.fires(exampleRule(r, scoped, false), c, false)
}

// fires reports whether the rule matches a unit of the call. With agentFacts
// the context fact subagent is the real one of the call.
func (e *Engine) fires(r Rule, c Call, agentFacts bool) bool {
	for _, u := range e.exampleView(agentFacts).units(&c) {
		if r.Evaluate(u).matched() {
			return true
		}
	}
	return false
}

// exampleCall turns an example into a call in the configured example
// environment. "Tool:input" selects a file or URL tool, anything else is Bash.
func (e *Engine) exampleCall(input string) Call {
	input = expandRepeat(input)
	// The expanded token-shaped value only feeds the rule under test. Results
	// and error messages keep the placeholder form of the example.
	if x, err := fakesecret.Expand(input); err == nil {
		input = x
	}
	env := e.cfg.ExampleEnv
	c := Call{Tool: "Bash", Command: input, Cwd: env.Cwd, ProjectDir: env.ProjectDir, Home: env.Home, Session: env.Session, Scratchpad: env.Scratchpad}
	tool, rest, ok := strings.Cut(input, ":")
	if !ok {
		return c
	}
	t := e.cfg.ExampleTools
	switch {
	case containsString(t.Search, tool):
		path, pattern, _ := strings.Cut(rest, "::")
		return Call{Tool: tool, Paths: []string{path}, Input: map[string]any{"pattern": pattern}, Cwd: env.Cwd, ProjectDir: env.ProjectDir, Home: env.Home, Session: env.Session, Scratchpad: env.Scratchpad}
	case containsString(t.Write, tool):
		in, file := exampleInput(rest)
		return Call{Tool: tool, Paths: []string{file}, Write: true, Input: in, Cwd: env.Cwd, ProjectDir: env.ProjectDir, Home: env.Home, Session: env.Session, Scratchpad: env.Scratchpad}
	case containsString(t.Read, tool):
		return Call{Tool: tool, Paths: []string{rest}, Cwd: env.Cwd, ProjectDir: env.ProjectDir, Home: env.Home, Session: env.Session, Scratchpad: env.Scratchpad}
	case containsString(t.URL, tool):
		return Call{Tool: tool, URL: rest, Cwd: env.Cwd, ProjectDir: env.ProjectDir, Home: env.Home, Session: env.Session, Scratchpad: env.Scratchpad}
	default:
		return c
	}
}

// exampleInput reads the part after "Tool:" of a file tool example. A part that
// starts with "{" is the whole tool input as JSON, as `zaslon explain
// --input-json` takes it, and names its file in file_path, so an example can
// carry the text that is written. Anything else is the path.
func exampleInput(rest string) (input map[string]any, file string) {
	if !strings.HasPrefix(rest, "{") {
		return nil, rest
	}
	if err := json.Unmarshal([]byte(rest), &input); err != nil {
		return nil, rest
	}
	file, _ = input["file_path"].(string)
	return input, file
}

// repeatToken matches "<<N*text>>" in an example. It is built per call
// because examples run only at load time.
func repeatToken() *regexp.Regexp {
	return regexp.MustCompile(`<<(\d{1,8})\*([^>]{0,64})>>`)
}

// expandRepeat replaces every "<<N*text>>" by text repeated N times, so that
// size limits can be exercised without a huge data file.
func expandRepeat(input string) string {
	re := repeatToken()
	return re.ReplaceAllStringFunc(input, func(tok string) string {
		m := re.FindStringSubmatch(tok)
		n, err := strconv.Atoi(m[1])
		if err != nil || n*len(m[2]) > maxRepeat {
			return tok
		}
		return strings.Repeat(m[2], n)
	})
}

// maxRepeat bounds an example's size so a policy file cannot ask for gigabytes.
const maxRepeat = 4 << 20

// exampleView returns the engine as examples must see it: an empty in-memory
// file system without links and an empty environment, so that the result does
// not depend on the machine, its temporary directories or the real home.
func (e *Engine) exampleView(agentFacts bool) *Engine {
	v := *e
	v.fs = emptyFS{fold: e.fold}
	v.getenv = func(string) string { return "" }
	v.canary = newExampleCanary(e.cfg.ExampleEnv)
	v.context = exampleContext{env: e.cfg.ExampleEnv, agent: agentFacts}
	return &v
}

// emptyFS is a file system with no files and no links.
type emptyFS struct{ fold bool }

func (emptyFS) EvalSymlinks(string) (string, error) { return "", fs.ErrNotExist }
func (emptyFS) ReadFile(string) ([]byte, error)     { return nil, fs.ErrNotExist }
func (emptyFS) ReadDir(string) ([]string, error)    { return nil, fs.ErrNotExist }
func (f emptyFS) CaseInsensitive() bool             { return f.fold }

// checkPlaceholders rejects an example with an unknown "{{fake:NAME}}"
// placeholder, so that a typo is a load error and not an example that
// silently stops matching.
func checkPlaceholders(ex Examples) error {
	groups := [][]string{ex.Match, ex.NotMatch}
	for _, g := range ex.InCwd {
		groups = append(groups, g.Match, g.NotMatch)
	}
	for _, g := range ex.InAgent {
		groups = append(groups, g.Match, g.NotMatch)
	}
	for _, list := range groups {
		for _, in := range list {
			if _, err := fakesecret.Expand(in); err != nil {
				return err
			}
		}
	}
	return nil
}
