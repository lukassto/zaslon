package policy

import (
	"regexp"
	"strings"
)

// composeAnalyzer finds new lines of a compose file that give a service access
// to the host: a privileged container, the namespaces of the host, extra
// capabilities, a profile that is switched off, and a bind mount of the engine
// socket, the root directory or another path that holds credentials. A service
// like this can leave its container and act as the person who runs the stack.
// Ports, named volumes and mounts of the project do not count.
type composeAnalyzer struct {
	lines    *linePatterns
	mounts   []string
	mountRe  *regexp.Regexp
	sourceRe *regexp.Regexp
	max      int
}

func buildComposeAnalyzer(cfg *ContentCfg, d *deps) (contentAnalyzer, error) {
	lp, err := newLinePatterns(checkCompose, cfg.Compose.Patterns, cfg.MaxFindings)
	if err != nil {
		return nil, err
	}
	mounts, err := d.expand(cfg.Compose.Mounts)
	if err != nil {
		return nil, err
	}
	return &composeAnalyzer{
		lines:    lp,
		mounts:   mounts,
		mountRe:  regexp.MustCompile(`^\s*-\s*["']?([^\s"']+:[^\s"']*)["']?\s*$`),
		sourceRe: regexp.MustCompile(`^\s*(?:-\s*)?(?:source|src)\s*:\s*["']?([^\s"']+)["']?\s*$`),
		max:      cfg.MaxFindings,
	}, nil
}

// Check implements [contentAnalyzer].
func (a *composeAnalyzer) Check() string { return checkCompose }

// Analyze implements [contentAnalyzer].
func (a *composeAnalyzer) Analyze(in contentText) contentResult {
	res := contentResult{Findings: a.lines.findings(in)}
	old := lineSet(in.old)
	for _, line := range strings.Split(in.text, "\n") {
		if _, same := old[strings.TrimSpace(line)]; same || len(res.Findings) >= a.max {
			continue
		}
		if a.badMount(line) {
			res.Findings = append(res.Findings, contentFinding{Check: checkCompose, Verdict: Ask, Class: classHostAccess, Subject: "host mount"})
			break
		}
	}
	return res
}

// badMount says whether a line is a short-form volume or the source of a
// long-form one that names a sensitive host path. A source alone has no target,
// so a placeholder target stands in for the pattern of the mount list.
func (a *composeAnalyzer) badMount(line string) bool {
	spec := ""
	if m := a.mountRe.FindStringSubmatch(line); m != nil {
		spec = m[1]
	} else if m := a.sourceRe.FindStringSubmatch(line); m != nil {
		spec = m[1] + ":x"
	}
	return spec != "" && anyWild(a.mounts, spec)
}
