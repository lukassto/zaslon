package policy

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// linePatterns judges the new lines of a text by named patterns. It is the
// common part of the compose and the scanner weakening analysers: both look for
// a setting that a tool reads line by line, and both leave a line alone that
// the old text already has, so an edit nearby does not repeat an old finding.
type linePatterns struct {
	check       string
	pats        []linePattern
	maxFindings int
}

type linePattern struct {
	name, class string
	files       []string
	re          *regexp.Regexp
}

func newLinePatterns(check string, cfg []LinePattern, maxFindings int) (*linePatterns, error) {
	if len(cfg) == 0 {
		return nil, errors.New("line patterns are empty")
	}
	lp := &linePatterns{check: check, maxFindings: maxFindings}
	for _, p := range cfg {
		re, err := regexp.Compile(p.Pattern)
		if err != nil {
			return nil, fmt.Errorf("line pattern %q: %w", p.Name, err)
		}
		if p.Name == "" || p.Class == "" {
			return nil, errors.New("a line pattern needs a name and a class")
		}
		lp.pats = append(lp.pats, linePattern{name: p.Name, class: p.Class, files: lowerAll(p.Files), re: re})
	}
	return lp, nil
}

// findings lists one finding per pattern that a new line of the text matches.
func (lp *linePatterns) findings(in contentText) []contentFinding {
	old := lineSet(in.old)
	var out []contentFinding
	seen := map[string]struct{}{}
	for _, line := range strings.Split(in.text, "\n") {
		if _, same := old[strings.TrimSpace(line)]; same {
			continue
		}
		for _, p := range lp.pats {
			if _, dup := seen[p.name]; dup || len(out) >= lp.maxFindings || !p.re.MatchString(line) {
				continue
			}
			if len(p.files) > 0 && !matchesFile(p.files, in.path) {
				continue
			}
			seen[p.name] = struct{}{}
			out = append(out, contentFinding{Check: lp.check, Verdict: Ask, Class: p.class, Subject: p.name})
		}
	}
	return out
}
