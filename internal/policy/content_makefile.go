package policy

import (
	"errors"
	"regexp"
	"strings"
)

// makefileAnalyzer hands the new recipe lines of a Makefile to the shell
// engine. A recipe is a shell command that runs whenever someone builds, so a
// download piped into a shell there is as bad as anywhere else. The analyser
// has no findings of its own: the verdict comes from the rules on the commands.
// A make variable is no shell syntax, so it is replaced by a placeholder first.
type makefileAnalyzer struct {
	vars        *regexp.Regexp
	placeholder string
	prefixes    string
}

func buildMakefileAnalyzer(cfg *ContentCfg, _ *deps) (contentAnalyzer, error) {
	m := cfg.Makefile
	if m.Placeholder == "" || m.Prefixes == "" {
		return nil, errors.New("makefile data is incomplete")
	}
	return &makefileAnalyzer{
		vars:        regexp.MustCompile(`\$[({][A-Za-z_][\w.\-]*[)}]|\$[@<^*?%+|]`),
		placeholder: m.Placeholder,
		prefixes:    m.Prefixes,
	}, nil
}

// Check implements [contentAnalyzer].
func (a *makefileAnalyzer) Check() string { return checkMakefile }

// Analyze implements [contentAnalyzer].
func (a *makefileAnalyzer) Analyze(in contentText) contentResult {
	before := map[string]struct{}{}
	for _, r := range a.recipes(in.old) {
		before[r] = struct{}{}
	}
	var res contentResult
	for _, r := range a.recipes(in.text) {
		if _, same := before[r]; same {
			continue
		}
		res.Scripts = append(res.Scripts, strings.ReplaceAll(a.vars.ReplaceAllString(r, a.placeholder), "$$", "$"))
	}
	return res
}

// recipes returns the recipe lines of a text, a line that continues with a
// backslash joined to the next, without the leading tab and prefix characters.
func (a *makefileAnalyzer) recipes(text string) []string {
	var out []string
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		if !strings.HasPrefix(lines[i], "\t") {
			continue
		}
		cmd := lines[i]
		for strings.HasSuffix(cmd, "\\") && i+1 < len(lines) {
			i++
			cmd = strings.TrimSuffix(cmd, "\\") + " " + strings.TrimSpace(lines[i])
		}
		cmd = strings.TrimLeft(cmd, "\t "+a.prefixes)
		if strings.TrimSpace(cmd) != "" {
			out = append(out, cmd)
		}
	}
	return out
}
