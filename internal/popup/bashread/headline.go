package bashread

import (
	"strings"
	"unicode"

	"github.com/lukassto/zaslon/internal/popup/conf"
	"github.com/lukassto/zaslon/internal/popup/text"
)

// PipeShellKey is the headline key of a pipe into a shell.
const PipeShellKey = "pipe-to-shell"

// Headliner turns a Bash command into the one sentence above it: the real
// operation, never a harmless cover. Texts come from the catalog and the ranks
// from [headline.danger]. Nothing here is a safety statement: it only decides
// which words sit above the exact command.
type Headliner struct {
	m        text.Catalog
	subTools map[string]bool
	shells   map[string]bool
	skipOpt  map[string]bool
	h        conf.Headline
}

// NewHeadliner builds a headliner from the catalog and the configuration.
func NewHeadliner(m text.Catalog, shape conf.Shape, h conf.Headline) *Headliner {
	return &Headliner{m: m, h: h, subTools: set(shape.SubcommandTools), shells: set(h.ShellPrograms), skipOpt: set(h.OptionTakesValue)}
}

func set(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, s := range items {
		out[s] = true
	}
	return out
}

func program(words []string) string {
	return words[0][strings.LastIndexByte(words[0], '/')+1:]
}

func (h *Headliner) subcommand(words []string) string {
	if !h.subTools[program(words)] {
		return ""
	}
	skip := false
	for _, w := range words[1:] {
		switch {
		case skip:
			skip = false
		case h.skipOpt[w]:
			skip = true
		case !strings.HasPrefix(w, "-"):
			return w
		}
	}
	return ""
}

func (h *Headliner) keys(s Step) []string {
	prog, sub := program(s.Words), h.subcommand(s.Words)
	if sub != "" {
		return []string{prog + " " + sub, prog}
	}
	return []string{prog}
}

func (h *Headliner) pipedShell(s Step) bool {
	return s.AfterPipe && h.shells[program(s.Words)]
}

func (h *Headliner) rank(s Step) int {
	rank := 0
	for _, k := range h.keys(s) {
		rank = max(rank, h.h.Danger[k])
	}
	if h.pipedShell(s) {
		return max(rank, h.h.PipeShellRank)
	}
	return rank
}

// StepText gives plain words for one command.
func (h *Headliner) StepText(s Step) string {
	if h.pipedShell(s) {
		return h.m.Headlines[PipeShellKey]
	}
	for _, k := range h.keys(s) {
		if t, ok := h.m.Headlines[k]; ok {
			return text.Neutralise(t)
		}
	}
	prog, sub := program(s.Words), h.subcommand(s.Words)
	if sub != "" {
		return h.m.T("headline_sub_unknown", "program", text.Neutralise(prog), "sub", text.Neutralise(sub))
	}
	if phrase, ok := h.m.Verbs[prog]; ok {
		return h.m.T("sentence_bash_known", "phrase", phrase)
	}
	return h.m.T("sentence_bash_unknown", "program", text.Neutralise(prog))
}

// Lead returns the opening words of the first step (program, then subcommand
// when adjacent). It is empty unless the command text really starts with them,
// so the window can set exactly that prefix in semibold.
func (h *Headliner) Lead(command string) string {
	src := strings.TrimLeftFunc(StripTrailingReason(command), unicode.IsSpace)
	steps := SplitSteps(src)
	if len(steps) == 0 {
		return ""
	}
	words := steps[0].Words
	candidates := []string{words[0]}
	if sub := h.subcommand(words); sub != "" {
		candidates = []string{words[0] + " " + sub, words[0]}
	}
	for _, c := range candidates {
		if strings.HasPrefix(src, c) {
			return c
		}
	}
	return ""
}

// Headline returns the sentence for a Bash command. A command with several
// steps says so, and names its most dangerous step when any has a rank.
func (h *Headliner) Headline(command string, compound bool) string {
	steps := SplitSteps(StripTrailingReason(command))
	switch {
	case len(steps) == 0:
		return h.m.T("sentence_bash_empty")
	case len(steps) == 1 && !compound:
		return h.StepText(steps[0])
	}
	ranked := steps[0]
	for _, s := range steps[1:] {
		if h.rank(s) > h.rank(ranked) {
			ranked = s
		}
	}
	if h.rank(ranked) > 0 {
		return h.m.T("headline_compound_danger", "step", h.StepText(ranked))
	}
	return h.m.T("headline_compound_first", "step", h.StepText(steps[0]))
}
