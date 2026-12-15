package policy

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// scannerAnalyzer finds edits that weaken the configuration of a scanner or a
// pre-commit tool (.pre-commit-config.yaml, .gitleaks.toml, its ignore file,
// lefthook). An agent that removes the hook that would catch its change, or
// adds an exception for it, turns the check off for itself. The entries of a
// format are the matches of one pattern per file kind, taken from the old text
// and from the new text: an entry that the old text has and the new text lacks
// was removed, and an exception that the new text has and the old text lacks
// was added. A text with no old text (a new file, an append) removes nothing,
// but every exception in it is new.
type scannerAnalyzer struct {
	kinds       []scannerKind
	exemptions  []scannerKind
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
	kinds, err := scannerKinds(cfg.Scanner.Entries)
	if err != nil {
		return nil, err
	}
	exemptions, err := scannerKinds(cfg.Scanner.Exemptions)
	if err != nil {
		return nil, err
	}
	return &scannerAnalyzer{kinds: kinds, exemptions: exemptions, maxFindings: cfg.MaxFindings}, nil
}

func scannerKinds(entries []ScannerEntry) ([]scannerKind, error) {
	out := make([]scannerKind, 0, len(entries))
	for _, e := range entries {
		re, err := regexp.Compile(e.Pattern)
		if err != nil {
			return nil, fmt.Errorf("scanner entry pattern %q: %w", e.Pattern, err)
		}
		if re.NumSubexp() != 1 || len(e.Files) == 0 {
			return nil, fmt.Errorf("scanner entry pattern %q needs one group and files", e.Pattern)
		}
		out = append(out, scannerKind{files: lowerAll(e.Files), re: re})
	}
	return out, nil
}

// Check implements [contentAnalyzer].
func (a *scannerAnalyzer) Check() string { return checkScannerConfig }

// Analyze implements [contentAnalyzer].
func (a *scannerAnalyzer) Analyze(in contentText) contentResult {
	var res contentResult
	if strings.TrimSpace(in.old) != "" {
		a.add(&res, classRemoved, a.kinds, in, in.old, in.text)
	}
	a.add(&res, classExempted, a.exemptions, in, in.text, in.old)
	return res
}

// add records, for the kinds of the file, the entries of from that to lacks.
func (a *scannerAnalyzer) add(res *contentResult, class string, kinds []scannerKind, in contentText, from, to string) {
	for _, k := range kinds {
		if !matchesFile(k.files, in.path) {
			continue
		}
		have := entrySet(k.re, to)
		var missing []string
		for id := range entrySet(k.re, from) {
			if _, kept := have[id]; !kept {
				missing = append(missing, id)
			}
		}
		sort.Strings(missing)
		for _, id := range missing {
			if len(res.Findings) < a.maxFindings {
				res.Findings = append(res.Findings, contentFinding{Check: checkScannerConfig, Verdict: Ask, Class: class, Subject: id})
			}
		}
	}
}

func entrySet(re *regexp.Regexp, text string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		out[m[1]] = struct{}{}
	}
	return out
}
