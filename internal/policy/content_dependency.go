package policy

import (
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
)

// dependencyAnalyzer finds dependencies of an npm manifest that an edit points
// at a URL or a repository. A package from the registry has a version number,
// a tag or a range; a dependency from a git address or a tarball is code that
// nobody published and that can change without a new version. A whole manifest
// is parsed by its dependency sections, a fragment is searched for
// `"name": "value"` pairs by shape, minus the keys that hold a URL but are no
// dependency (homepage, repository).
type dependencyAnalyzer struct {
	sections    []string
	sources     []string
	ignore      map[string]struct{}
	pair        *regexp.Regexp
	maxFindings int
}

func buildDependencyAnalyzer(cfg *ContentCfg, _ *deps) (contentAnalyzer, error) {
	c := cfg.Dependency
	if len(c.Sections) == 0 || len(c.Sources) == 0 {
		return nil, errors.New("dependency data is incomplete")
	}
	ign := map[string]struct{}{}
	for _, k := range c.IgnoreKeys {
		ign[k] = struct{}{}
	}
	return &dependencyAnalyzer{
		sections: c.Sections, sources: c.Sources, ignore: ign, maxFindings: cfg.MaxFindings,
		pair: regexp.MustCompile(`"([^"\\]{1,214})"\s*:\s*"((?:[^"\\]|\\.){1,512})"`),
	}, nil
}

// Check implements [contentAnalyzer].
func (a *dependencyAnalyzer) Check() string { return checkDependency }

// Analyze implements [contentAnalyzer]. A manifest that does not parse is the
// business of the lifecycle analyser, which asks for it.
func (a *dependencyAnalyzer) Analyze(in contentText) contentResult {
	var now, before map[string]string
	if in.fragment {
		now, before = a.pairs(in.text), a.pairs(in.old)
	} else {
		var ok bool
		if now, ok = a.sectionPairs(in.text); !ok {
			return contentResult{}
		}
		before, _ = a.sectionPairs(in.old)
	}
	names := make([]string, 0, len(now))
	for name, v := range now {
		if before[name] != v && anyWild(a.sources, v) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) > a.maxFindings {
		names = names[:a.maxFindings]
	}
	var res contentResult
	for _, n := range names {
		res.Findings = append(res.Findings, contentFinding{Check: checkDependency, Verdict: Ask, Class: classDepSource, Subject: n})
	}
	return res
}

func (a *dependencyAnalyzer) sectionPairs(text string) (map[string]string, bool) {
	var doc map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &doc) != nil {
		return nil, false
	}
	out := map[string]string{}
	for _, s := range a.sections {
		var deps map[string]string
		if json.Unmarshal(doc[s], &deps) != nil {
			continue
		}
		for n, v := range deps {
			out[n] = v
		}
	}
	return out, true
}

func (a *dependencyAnalyzer) pairs(text string) map[string]string {
	out := map[string]string{}
	for _, m := range a.pair.FindAllStringSubmatch(text, -1) {
		if _, skip := a.ignore[strings.ToLower(m[1])]; !skip {
			out[m[1]] = m[2]
		}
	}
	return out
}
