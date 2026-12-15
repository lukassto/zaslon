package policy

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// buildScriptAnalyzer finds process execution and download primitives in new
// lines of the scripts that a build tool runs on its own (setup.py, conftest.py,
// noxfile.py, build.rs, Rakefile). Those files run code with the rights of the
// person who builds, so an agent that adds a primitive there gets code run
// later without asking. The primitives are data: one pattern per way to start a
// process or fetch code in the languages of these files. Lines the old text
// already holds are not new.
type buildScriptAnalyzer struct {
	prims       []buildPrimitive
	maxFindings int
}

type buildPrimitive struct {
	name string
	re   *regexp.Regexp
}

func buildBuildScriptAnalyzer(cfg *ContentCfg, _ *deps) (contentAnalyzer, error) {
	if len(cfg.BuildScript.Primitives) == 0 {
		return nil, errors.New("build script primitives are empty")
	}
	a := &buildScriptAnalyzer{maxFindings: cfg.MaxFindings}
	for _, p := range cfg.BuildScript.Primitives {
		re, err := regexp.Compile(p.Pattern)
		if err != nil {
			return nil, fmt.Errorf("build script primitive %q: %w", p.Name, err)
		}
		if p.Name == "" {
			return nil, errors.New("build script primitive without a name")
		}
		a.prims = append(a.prims, buildPrimitive{name: p.Name, re: re})
	}
	return a, nil
}

// Check implements [contentAnalyzer].
func (a *buildScriptAnalyzer) Check() string { return checkBuildScript }

// Analyze implements [contentAnalyzer].
func (a *buildScriptAnalyzer) Analyze(in contentText) contentResult {
	old := lineSet(in.old)
	var res contentResult
	seen := map[string]struct{}{}
	for _, line := range strings.Split(in.text, "\n") {
		if _, same := old[strings.TrimSpace(line)]; same {
			continue
		}
		for _, p := range a.prims {
			if _, dup := seen[p.name]; dup || len(res.Findings) >= a.maxFindings || !p.re.MatchString(line) {
				continue
			}
			seen[p.name] = struct{}{}
			res.Findings = append(res.Findings, contentFinding{Check: checkBuildScript, Verdict: Ask, Class: classExec, Subject: p.name})
		}
	}
	return res
}

// lineSet returns the trimmed lines of a text.
func lineSet(text string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, l := range strings.Split(text, "\n") {
		out[strings.TrimSpace(l)] = struct{}{}
	}
	return out
}
