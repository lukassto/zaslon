package policy

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// scannerAnalyzer finds hooks that an edit takes out of the configuration of a
// scanner or a pre-commit tool (.pre-commit-config.yaml, .gitleaks.toml,
// lefthook). An agent that removes the hook that would catch its change turns
// the check off for itself. The entries of a format are the matches of one
// pattern per file kind, taken from the old text and from the new text: an
// entry that the old text has and the new text lacks was removed. A text with
// no old text (a new file, an append) removes nothing.
type scannerAnalyzer struct {
	kinds       []scannerKind
	maxFindings int
}

type scannerKind struct {
	files []string
	re    *regexp.Regexp
}

func buildScannerAnalyzer(cfg *ContentCfg, _ *deps) (contentAnalyzer, error) {
	if len(cfg.Scanner.Entries) == 0 {
		return nil, errors.New("scanner entries are empty")
	}
	a := &scannerAnalyzer{maxFindings: cfg.MaxFindings}
	for _, e := range cfg.Scanner.Entries {
		re, err := regexp.Compile(e.Pattern)
		if err != nil {
			return nil, fmt.Errorf("scanner entry pattern %q: %w", e.Pattern, err)
		}
		if re.NumSubexp() != 1 || len(e.Files) == 0 {
			return nil, fmt.Errorf("scanner entry pattern %q needs one group and files", e.Pattern)
		}
		a.kinds = append(a.kinds, scannerKind{files: lowerAll(e.Files), re: re})
	}
	return a, nil
}

// Check implements [contentAnalyzer].
func (a *scannerAnalyzer) Check() string { return checkScannerConfig }

// Analyze implements [contentAnalyzer].
func (a *scannerAnalyzer) Analyze(in contentText) contentResult {
	var res contentResult
	if strings.TrimSpace(in.old) == "" {
		return res
	}
	for _, k := range a.kinds {
		if !matchesFile(k.files, in.path) {
			continue
		}
		now := entrySet(k.re, in.text)
		var gone []string
		for id := range entrySet(k.re, in.old) {
			if _, kept := now[id]; !kept {
				gone = append(gone, id)
			}
		}
		sort.Strings(gone)
		for _, id := range gone {
			if len(res.Findings) < a.maxFindings {
				res.Findings = append(res.Findings, contentFinding{Check: checkScannerConfig, Verdict: Ask, Class: classRemoved, Subject: id})
			}
		}
	}
	return res
}

func entrySet(re *regexp.Regexp, text string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		out[m[1]] = struct{}{}
	}
	return out
}
