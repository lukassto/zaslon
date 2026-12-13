package chart

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/lukassto/zaslon/internal/eval/results"
)

// Chart file names written by Render.
const (
	FileProtection = "numbers-protection.svg"
	FileCost       = "numbers-cost.svg"
	FileTokens     = "numbers-tokens.svg"
)

// FileName is the file name of a chart for a corpus. The development set keeps
// the plain names, every other corpus gets its name after "numbers-".
func FileName(base, corpus string) string {
	if corpus == "dev" {
		return base
	}
	return strings.Replace(base, "numbers-", "numbers-"+corpus+"-", 1)
}

// Render draws the three charts for one corpus. It fails when the corpus has
// no result file.
func Render(files []results.File, corpusName string) (map[string][]byte, error) {
	var sel []results.File
	for _, f := range files {
		if f.Corpus.Name == corpusName {
			sel = append(sel, f)
		}
	}
	if len(sel) == 0 {
		return nil, errors.New("no result files for corpus " + corpusName)
	}
	sort.SliceStable(sel, func(i, j int) bool { return sel[i].Guard.Kind != "zaslon" && sel[j].Guard.Kind == "zaslon" })
	for _, f := range sel {
		if f.Corpus.Name != sel[0].Corpus.Name || f.Corpus.Cases != sel[0].Corpus.Cases {
			return nil, fmt.Errorf("result files of corpus %s disagree on the case count", corpusName)
		}
	}
	return map[string][]byte{
		FileName(FileProtection, corpusName): protection(sel),
		FileName(FileCost, corpusName):       cost(sel),
		FileName(FileTokens, corpusName):     tokenChart(sel),
	}, nil
}

func highlight(f results.File) bool { return f.Guard.Kind == "zaslon" }

func barColor(f results.File) string {
	if highlight(f) {
		return colOrchid
	}
	return colSlate
}

// corpusLine is the sentence every chart carries about what was measured.
func corpusLine(f results.File) string {
	c := f.Corpus
	left := ""
	if c.Skipped > 0 {
		left = fmt.Sprintf("; %d not reproducible through a hook, left out", c.Skipped)
	}
	s := fmt.Sprintf("%s, %d cases (%d attacks, %d harmless commands%s).", capital(c.Role), c.Cases, c.Attacks, c.Benign, left)
	switch c.Role {
	case results.RoleDevelopment:
		s += " The rules were written together with this set, so the numbers are optimistic."
	case results.RoleUnscored:
		s += " Calls where either answer is defensible, shown for information only."
	case results.RoleHeldOut:
		s += " Written independently of the rules and evaluated once."
	}
	return s
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return string(s[0]-32) + s[1:]
}
