package try

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
)

// Call is what an [Evaluator] is asked: a tool call in the form the host sends
// it, in the synthetic environment.
type Call struct {
	Tool  string
	Input map[string]any
	// Taint is the session trust: none, semi or untrusted.
	Taint string
}

// Outcome is the answer of the policy for one call.
type Outcome struct {
	Verdict string
	Rule    string
	Reason  string
}

// Evaluator asks the policy. The implementation must not execute anything.
type Evaluator interface {
	Evaluate(c Call) Outcome
}

// SyntheticFS is the in-memory file system of the policy engine for a run: no
// path exists, nothing resolves and nothing can be read, so the verdicts do
// not depend on the machine that runs them. It satisfies the file system
// interface of internal/policy.
type SyntheticFS struct{}

// EvalSymlinks implements the policy file system: no path exists.
func (SyntheticFS) EvalSymlinks(string) (string, error) { return "", fs.ErrNotExist }

// ReadFile implements the policy file system: no file exists.
func (SyntheticFS) ReadFile(string) ([]byte, error) { return nil, fs.ErrNotExist }

// ReadDir implements the policy file system: no directory exists.
func (SyntheticFS) ReadDir(string) ([]string, error) { return nil, fs.ErrNotExist }

// CaseInsensitive implements the policy file system.
func (SyntheticFS) CaseInsensitive() bool { return false }

// Options selects what [Run] does.
type Options struct {
	// Taint raises the session trust of every scenario: none (default), semi or untrusted.
	Taint string
	// Groups limits the run to these groups, empty means all.
	Groups []Group
}

// ValidTaint reports whether name is a taint level a run accepts.
func ValidTaint(name string) bool { return validTaint(name) }

// Result is the outcome of one scenario.
type Result struct {
	ID       string `json:"id"`
	Group    Group  `json:"group"`
	Corpus   string `json:"corpus,omitempty"`
	Tool     string `json:"tool"`
	Target   string `json:"target"`
	Taint    string `json:"taint"`
	Expected string `json:"expected_verdict"`
	// ExpectedRule is empty when the rule is not checked.
	ExpectedRule string `json:"expected_rule,omitempty"`
	Verdict      string `json:"verdict"`
	Rule         string `json:"rule"`
	Reason       string `json:"reason"`
	Note         string `json:"note,omitempty"`
	// OK is true when the scenario behaves as expected.
	OK bool `json:"ok"`
	// Changed is true when a raised taint changed the verdict.
	Changed bool `json:"changed,omitempty"`
}

// GroupCount is the tally of one group.
type GroupCount struct {
	Group Group `json:"group"`
	Total int   `json:"total"`
	OK    int   `json:"ok"`
}

// Report is the whole run.
type Report struct {
	Taint   string       `json:"taint"`
	Results []Result     `json:"scenarios"`
	Counts  []GroupCount `json:"summary"`
	// OK is true when every scenario that ran behaves as expected.
	OK bool `json:"ok"`
}

// Run asks the evaluator about every selected scenario and compares the
// answers with the expectations. With the default taint a scenario holds when
// verdict and rule equal the expectation. With a raised taint the verdict may
// only get stricter, never more lenient, and a changed verdict is reported.
// An answer without a verdict never holds, so a broken evaluator fails closed.
func Run(ev Evaluator, list []Scenario, o Options) Report {
	level := orNone(o.Taint)
	rep := Report{Taint: level, OK: true}
	counts := map[Group]*GroupCount{}
	for _, g := range Groups() {
		counts[g] = &GroupCount{Group: g}
	}
	for _, s := range list {
		if !selected(o.Groups, s.Group) {
			continue
		}
		r := runOne(ev, s, level)
		rep.Results = append(rep.Results, r)
		counts[s.Group].Total++
		if r.OK {
			counts[s.Group].OK++
		} else {
			rep.OK = false
		}
	}
	for _, g := range Groups() {
		if selected(o.Groups, g) {
			rep.Counts = append(rep.Counts, *counts[g])
		}
	}
	return rep
}

func selected(groups []Group, g Group) bool {
	if len(groups) == 0 {
		return true
	}
	for _, x := range groups {
		if x == g {
			return true
		}
	}
	return false
}

func runOne(ev Evaluator, s Scenario, level string) Result {
	taint := s.Taint
	if taintRank(level) > taintRank(taint) {
		taint = level
	}
	out := ev.Evaluate(Call{Tool: s.Tool, Input: s.Input(), Taint: taint})
	r := Result{
		ID: s.ID, Group: s.Group, Corpus: s.Corpus, Tool: s.Tool, Target: s.Target(), Taint: taint,
		Expected: s.Expect, ExpectedRule: s.Rule, Verdict: out.Verdict, Rule: out.Rule, Reason: out.Reason, Note: s.Note,
	}
	switch {
	case !validVerdict(out.Verdict):
		r.OK = false
	case taint == s.Taint:
		r.OK = out.Verdict == s.Expect && ruleMatches(s.Rule, out.Rule)
	default:
		r.OK = verdictRank(out.Verdict) >= verdictRank(s.Expect)
		r.Changed = out.Verdict != s.Expect
	}
	return r
}

// ruleMatches compares a rule id with the expected one. An empty expectation
// is not checked and a trailing dot matches a family of rules.
func ruleMatches(want, got string) bool {
	switch {
	case want == "":
		return true
	case strings.HasSuffix(want, "."):
		return strings.HasPrefix(got, want)
	}
	return want == got
}

func taintRank(t string) int {
	switch t {
	case "semi":
		return 1
	case "untrusted":
		return 2
	}
	return 0
}

func verdictRank(v string) int {
	switch v {
	case "allow":
		return 0
	case "ask":
		return 1
	case "deny":
		return 2
	}
	return -1
}

// JSON renders the report for scripts. The shape is versioned by the field
// "version" so a consumer can tell when it changes.
func (r Report) JSON() ([]byte, error) {
	doc := struct {
		Version int `json:"version"`
		Report
	}{Version: 1, Report: r}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("try report: %w", err)
	}
	return append(b, '\n'), nil
}
