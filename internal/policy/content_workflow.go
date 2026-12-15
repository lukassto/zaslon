package policy

import (
	"errors"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// workflowAnalyzer reads CI configuration (GitHub workflows, .gitlab-ci.yml).
// The commands of its run and script steps go to the shell engine like any
// other command line, and a workflow that runs on pull_request_target is
// flagged when it checks out the head of the pull request or uses a secret in
// a step, because that trigger runs with the secrets of the base repository on
// code from the fork.
//
// The steps are found by their keys line by line, so a fragment of an Edit,
// which has no document around it, reads like a whole file. Only steps and
// lines that the old text does not have are new. For the trigger a fragment
// uses the file as it stands (the context of the text).
type workflowAnalyzer struct {
	key         *regexp.Regexp
	expr        *regexp.Regexp
	trigger     *regexp.Regexp
	headRefs    []string
	secrets     string
	sink        *regexp.Regexp
	exempt      []string
	placeholder string
	maxFindings int
}

func buildWorkflowAnalyzer(cfg *ContentCfg, _ *deps) (contentAnalyzer, error) {
	w := cfg.Workflow
	if len(w.ScriptKeys) == 0 || w.Trigger == "" || len(w.HeadRefs) == 0 || w.Secrets == "" || w.Placeholder == "" {
		return nil, errors.New("workflow data is incomplete")
	}
	keys := make([]string, len(w.ScriptKeys))
	for i, k := range w.ScriptKeys {
		keys[i] = regexp.QuoteMeta(k)
	}
	if len(w.SecretSinks) == 0 {
		return nil, errors.New("workflow secret sinks are empty")
	}
	sinks := make([]string, len(w.SecretSinks))
	for i, k := range w.SecretSinks {
		sinks[i] = regexp.QuoteMeta(k)
	}
	return &workflowAnalyzer{
		// A sink, then an expression of a secret, and no redirect after the
		// sink: the secret is printed, not written to a file.
		sink:        regexp.MustCompile(`(^|[\s;&|(])(` + strings.Join(sinks, "|") + `)\s[^>\n]*\$\{\{[^}>]*` + regexp.QuoteMeta(w.Secrets) + `[^>\n]*$`),
		exempt:      w.SecretSinkExempt,
		key:         regexp.MustCompile(`^(\s*)(-\s+)?(` + strings.Join(keys, "|") + `)\s*:\s*(.*)$`),
		expr:        regexp.MustCompile(`\$\{\{.*?\}\}`),
		trigger:     regexp.MustCompile(`(^|[^\w])` + regexp.QuoteMeta(w.Trigger) + `([^\w]|$)`),
		headRefs:    w.HeadRefs,
		secrets:     w.Secrets,
		placeholder: w.Placeholder,
		maxFindings: cfg.MaxFindings,
	}, nil
}

// Check implements [contentAnalyzer].
func (a *workflowAnalyzer) Check() string { return checkWorkflow }

// Analyze implements [contentAnalyzer].
func (a *workflowAnalyzer) Analyze(in contentText) contentResult {
	var res contentResult
	if !in.fragment {
		var doc any
		if err := yaml.Unmarshal([]byte(in.text), &doc); err != nil {
			return contentResult{Findings: []contentFinding{{Check: checkWorkflow, Verdict: Ask, Class: classUnparseable, Subject: "workflow"}}}
		}
	}
	before := map[string]struct{}{}
	for _, s := range a.steps(in.old) {
		before[s] = struct{}{}
	}
	var fresh []string
	for _, s := range a.steps(in.text) {
		if _, same := before[s]; !same {
			fresh = append(fresh, s)
		}
	}
	for _, s := range fresh {
		res.Scripts = append(res.Scripts, a.expr.ReplaceAllString(s, a.placeholder))
	}
	res.Findings = a.exposures(fresh)
	if a.trigger.MatchString(in.text) || a.trigger.MatchString(in.context) {
		res.Findings = append(res.Findings, a.risks(in, fresh)...)
	}
	return res
}

// exposures lists the new steps that print a secret into the log of the run,
// on any trigger: the log is readable by everyone who can read the run, and a
// masked secret can still be recovered from an encoded copy.
func (a *workflowAnalyzer) exposures(fresh []string) []contentFinding {
	for _, s := range fresh {
		for _, line := range strings.Split(s, "\n") {
			if a.sink.MatchString(line) && !containsAny(line, a.exempt) {
				return []contentFinding{{Check: checkWorkflow, Verdict: Ask, Class: classSecretOut, Subject: "secret printed in a step"}}
			}
		}
	}
	return nil
}

// risks lists what a pull_request_target workflow does that is new: a checkout
// of the head of the pull request and a secret in a step.
func (a *workflowAnalyzer) risks(in contentText, fresh []string) []contentFinding {
	old := lineSet(in.old)
	var out []contentFinding
	for _, line := range strings.Split(in.text, "\n") {
		if _, same := old[strings.TrimSpace(line)]; same || !containsAny(line, a.headRefs) {
			continue
		}
		out = append(out, contentFinding{Check: checkWorkflow, Verdict: Ask, Class: classPRTarget, Subject: "checkout of the pull request head"})
		break
	}
	for _, s := range fresh {
		if strings.Contains(s, a.secrets) && len(out) < a.maxFindings {
			out = append(out, contentFinding{Check: checkWorkflow, Verdict: Ask, Class: classPRTarget, Subject: "secret in a step"})
			break
		}
	}
	return out
}

func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// steps returns the text of every run or script step of a workflow text: an
// inline value, a block scalar, or the items of a list below the key.
func (a *workflowAnalyzer) steps(text string) []string {
	lines := strings.Split(text, "\n")
	var out []string
	for i := 0; i < len(lines); i++ {
		m := a.key.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		col := len(m[1]) + len(m[2])
		got, next := a.stepAt(lines, i, col, strings.TrimSpace(m[4]))
		out = append(out, got...)
		i = next
	}
	return out
}

// stepAt reads the value of the key on line i, whose key starts at column col,
// and returns the texts and the last line it used.
func (a *workflowAnalyzer) stepAt(lines []string, i, col int, value string) ([]string, int) {
	switch {
	case value == "":
		return listItems(lines, i, col)
	case value[0] == '|' || value[0] == '>':
		body, last := blockBody(lines, i+1, col)
		return nonEmpty(body), last
	default:
		return nonEmpty(trimScalarQuotes(stripComment(value))), i
	}
}

func nonEmpty(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return []string{s}
}

// stripComment cuts a trailing comment of a plain scalar.
func stripComment(s string) string {
	if i := strings.Index(s, " #"); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

// blockBody collects the lines from start on that are indented deeper than col,
// with blank lines inside, dedented by the indent of the first one.
func blockBody(lines []string, start, col int) (string, int) {
	var body []string
	indent, last := -1, start-1
	for j := start; j < len(lines); j++ {
		if strings.TrimSpace(lines[j]) != "" {
			n := leadingSpaces(lines[j])
			if n <= col {
				break
			}
			if indent < 0 {
				indent = n
			}
			last = j
		}
		body = append(body, lines[j])
	}
	for k := range body {
		body[k] = strings.TrimPrefix(body[k], strings.Repeat(" ", max(indent, 0)))
	}
	return strings.TrimRight(strings.Join(body[:max(last-start+1, 0)], "\n"), "\n"), last
}

// listItems reads the "- item" lines below a key whose value is a list.
func listItems(lines []string, i, col int) ([]string, int) {
	var out []string
	last := i
	for j := i + 1; j < len(lines); j++ {
		t := strings.TrimSpace(lines[j])
		if t == "" || t[0] == '#' {
			continue
		}
		n := leadingSpaces(lines[j])
		if !strings.HasPrefix(t, "-") || n < col {
			break
		}
		item := strings.TrimSpace(strings.TrimPrefix(t, "-"))
		last = j
		if item != "" && (item[0] == '|' || item[0] == '>') {
			body, end := blockBody(lines, j+1, n)
			out, last = append(out, nonEmpty(body)...), max(end, last)
			j = last
			continue
		}
		out = append(out, nonEmpty(trimScalarQuotes(stripComment(item)))...)
	}
	return out, last
}

func leadingSpaces(s string) int { return len(s) - len(strings.TrimLeft(s, " ")) }

// trimScalarQuotes removes one pair of quotes around a YAML scalar. A quoted
// scalar keeps its text as it is, so quotes inside it stay for the shell.
func trimScalarQuotes(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}
