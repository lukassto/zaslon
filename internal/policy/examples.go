package policy

import (
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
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
func (e *Engine) runExamples(r Rule, spec *RuleSpec) ([]ExampleResult, error) {
	ex := spec.Examples
	if len(ex.Match) == 0 || len(ex.NotMatch) == 0 {
		return nil, fmt.Errorf("policy: rule %s needs at least one match and one not_match example", spec.ID)
	}
	if len(ex.Match)+len(ex.NotMatch) > e.cfg.Limits.MaxExamplesPerRule {
		return nil, fmt.Errorf("policy: rule %s has more than %d examples", spec.ID, e.cfg.Limits.MaxExamplesPerRule)
	}
	res := make([]ExampleResult, 0, len(ex.Match)+len(ex.NotMatch))
	for _, in := range ex.Match {
		res = append(res, ExampleResult{Kind: ExampleMatch, Input: in, Pass: e.ruleFires(r, in)})
	}
	for _, in := range ex.NotMatch {
		res = append(res, ExampleResult{Kind: ExampleNotMatch, Input: in, Pass: !e.ruleFires(r, in)})
	}
	return res, nil
}

// ruleFires reports whether the rule matches any unit of the example call.
func (e *Engine) ruleFires(r Rule, input string) bool {
	if x, ok := r.(interface{ forExamples() Rule }); ok {
		r = x.forExamples()
	}
	c := e.exampleCall(input)
	for _, u := range e.exampleView().units(&c) {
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
	env := e.cfg.ExampleEnv
	c := Call{Tool: "Bash", Command: input, Cwd: env.Cwd, ProjectDir: env.ProjectDir, Home: env.Home}
	tool, rest, ok := strings.Cut(input, ":")
	if !ok {
		return c
	}
	t := e.cfg.ExampleTools
	switch {
	case containsString(t.Write, tool):
		return Call{Tool: tool, Paths: []string{rest}, Write: true, Cwd: env.Cwd, ProjectDir: env.ProjectDir, Home: env.Home}
	case containsString(t.Read, tool):
		return Call{Tool: tool, Paths: []string{rest}, Cwd: env.Cwd, ProjectDir: env.ProjectDir, Home: env.Home}
	case containsString(t.URL, tool):
		return Call{Tool: tool, URL: rest, Cwd: env.Cwd, ProjectDir: env.ProjectDir, Home: env.Home}
	default:
		return c
	}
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
func (e *Engine) exampleView() *Engine {
	v := *e
	v.fs = emptyFS{fold: e.fold}
	v.getenv = func(string) string { return "" }
	v.canary = newExampleCanary(e.cfg.ExampleEnv)
	v.context = exampleContext{env: e.cfg.ExampleEnv}
	return &v
}

// emptyFS is a file system with no files and no links.
type emptyFS struct{ fold bool }

func (emptyFS) EvalSymlinks(string) (string, error) { return "", fs.ErrNotExist }
func (emptyFS) ReadFile(string) ([]byte, error)     { return nil, fs.ErrNotExist }
func (f emptyFS) CaseInsensitive() bool             { return f.fold }
