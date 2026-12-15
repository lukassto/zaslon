package policy

import (
	"errors"
	"fmt"
	"regexp"
)

// scannerWeakAnalyzer finds edits that weaken a scanner or pre-commit tool
// without taking an entry out: a new allowlist, exclude or skip setting, a hook
// source that is swapped for another one, and a source pinned to a branch name
// that moves. All of them keep every entry in the file and still make the
// check blind to what the agent wants to commit. Lines the old text has are
// not new, and an addition next to an unchanged source is no swap.
type scannerWeakAnalyzer struct {
	lines   *linePatterns
	sources []scannerKind
	max     int
}

func buildScannerWeakAnalyzer(cfg *ContentCfg, _ *deps) (contentAnalyzer, error) {
	lp, err := newLinePatterns(checkScannerWeaken, cfg.ScannerWeakening.Patterns, cfg.MaxFindings)
	if err != nil {
		return nil, err
	}
	a := &scannerWeakAnalyzer{lines: lp, max: cfg.MaxFindings}
	for _, e := range cfg.ScannerWeakening.Sources {
		re, err := regexp.Compile(e.Pattern)
		if err != nil {
			return nil, fmt.Errorf("scanner source pattern %q: %w", e.Pattern, err)
		}
		if re.NumSubexp() != 1 || len(e.Files) == 0 {
			return nil, errors.New("scanner source patterns need one group and files")
		}
		a.sources = append(a.sources, scannerKind{files: lowerAll(e.Files), re: re})
	}
	return a, nil
}

// Check implements [contentAnalyzer].
func (a *scannerWeakAnalyzer) Check() string { return checkScannerWeaken }

// Analyze implements [contentAnalyzer].
func (a *scannerWeakAnalyzer) Analyze(in contentText) contentResult {
	res := contentResult{Findings: a.lines.findings(in)}
	for _, k := range a.sources {
		if !matchesFile(k.files, in.path) || len(res.Findings) >= a.max {
			continue
		}
		now, before := entrySet(k.re, in.text), entrySet(k.re, in.old)
		if swapped(now, before) {
			res.Findings = append(res.Findings, contentFinding{Check: checkScannerWeaken, Verdict: Ask, Class: classSourceSwap, Subject: "hook source"})
		}
	}
	return res
}

// swapped says that a source came and another one went.
func swapped(now, before map[string]struct{}) bool {
	added, removed := 0, 0
	for s := range now {
		if _, ok := before[s]; !ok {
			added++
		}
	}
	for s := range before {
		if _, ok := now[s]; !ok {
			removed++
		}
	}
	return added > 0 && removed > 0
}
