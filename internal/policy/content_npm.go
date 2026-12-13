package policy

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
)

// lifecycleAnalyzer finds scripts of an npm manifest that run when the package
// is installed or published, which an agent adds or changes. Their text goes
// to the shell engine.
type lifecycleAnalyzer struct {
	patterns []string
	// pair finds `"key": "value"` in a fragment, where the document around it
	// is not there to parse.
	pair        *regexp.Regexp
	maxFindings int
}

func buildLifecycleAnalyzer(cfg *ContentCfg, _ *deps) (contentAnalyzer, error) {
	if len(cfg.Lifecycle.Scripts) == 0 {
		return nil, errors.New("lifecycle scripts are empty")
	}
	re := regexp.MustCompile(`"([^"\\]{1,64})"\s*:\s*("(?:[^"\\]|\\.)*")`)
	return &lifecycleAnalyzer{patterns: cfg.Lifecycle.Scripts, pair: re, maxFindings: cfg.MaxFindings}, nil
}

// Check implements [contentAnalyzer].
func (a *lifecycleAnalyzer) Check() string { return checkLifecycle }

// Analyze implements [contentAnalyzer]. A whole manifest is parsed, and one
// that does not parse asks. A fragment is searched for the pairs, by shape.
func (a *lifecycleAnalyzer) Analyze(in contentText) contentResult {
	var now, before map[string]string
	if in.fragment {
		now, before = a.pairs(in.text), a.pairs(in.old)
	} else {
		var err error
		if now, err = a.manifestScripts(in.text); err != nil {
			return contentResult{Findings: []contentFinding{{Check: checkLifecycle, Verdict: Ask, Class: classUnparseable, Subject: "package.json"}}}
		}
		before, _ = a.manifestScripts(in.old)
	}
	names := make([]string, 0, len(now))
	for name, body := range now {
		if body != "" && before[name] != body {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) > a.maxFindings {
		names = names[:a.maxFindings]
	}
	var res contentResult
	for _, name := range names {
		res.Findings = append(res.Findings, contentFinding{Check: checkLifecycle, Verdict: Ask, Class: classLifecycle, Subject: name})
		res.Scripts = append(res.Scripts, now[name])
	}
	return res
}

// manifestScripts returns the lifecycle scripts of a whole manifest by name.
// A manifest without scripts, or with scripts of another shape, has none; a
// document that is no JSON object is an error. An empty old text has none.
func (a *lifecycleAnalyzer) manifestScripts(text string) (map[string]string, error) {
	if text == "" {
		return nil, errors.New("empty manifest")
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	out := map[string]string{}
	var scripts map[string]json.RawMessage
	if json.Unmarshal(doc["scripts"], &scripts) != nil {
		return out, nil
	}
	for name, raw := range scripts {
		var body string
		if a.lifecycle(name) && json.Unmarshal(raw, &body) == nil {
			out[name] = body
		}
	}
	return out, nil
}

// pairs returns the lifecycle script pairs found in a fragment by name.
func (a *lifecycleAnalyzer) pairs(text string) map[string]string {
	out := map[string]string{}
	for _, m := range a.pair.FindAllStringSubmatch(text, -1) {
		var body string
		if a.lifecycle(m[1]) && json.Unmarshal([]byte(m[2]), &body) == nil {
			out[m[1]] = body
		}
	}
	return out
}

func (a *lifecycleAnalyzer) lifecycle(name string) bool { return anyWild(a.patterns, name) }
