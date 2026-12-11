package cli

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/policy"
)

// RuleCheckInput is what the rule checker needs from the resolved settings.
type RuleCheckInput struct {
	Config  config.Config
	Sources []policy.RuleSource
	// Wrappers is the user wrapper table, nil when there is none. The examples
	// run with it, because the hook judges the commands behind a wrapper.
	Wrappers []byte
}

// RuleChecker loads rule packs and runs their examples against the real
// engine. The composition root supplies it, like the engine factory.
type RuleChecker func(RuleCheckInput) ([]policy.RuleReport, error)

// runRules is `zaslon test --rules PATH`: it loads the rule packs at PATH (a
// file or a directory), runs every inline example and prints a table with one
// row per rule.
func (c corpusCmd) runRules(path string) int {
	if c.Rules == nil {
		return c.fail(errors.New(c.Msg.Text("cli.rules.no_checker")))
	}
	srcs, err := c.ruleSources(path)
	if err != nil {
		return c.fail(err)
	}
	if len(srcs) == 0 {
		return c.usageError("cli.usage.test", c.Msg.Text("cli.rules.none", "path", path))
	}
	res, err := c.resolve(nil)
	if err != nil {
		return c.fail(err)
	}
	wrappers, err := c.wrappers(res.Config)
	if err != nil {
		return c.fail(err)
	}
	reports, err := c.Rules(RuleCheckInput{Config: res.Config, Sources: srcs, Wrappers: wrappers})
	if err != nil {
		return c.fail(err)
	}
	failed := 0
	for _, r := range reports {
		if !c.printRule(r) {
			failed++
		}
	}
	c.printf(c.Out, "cli.rules.summary", "total", strconv.Itoa(len(reports)), "failed", strconv.Itoa(failed))
	if failed > 0 {
		return ExitFail
	}
	return ExitOK
}

// ruleSources reads one policy file, or every rule file of a directory in
// the order the file system lists them.
func (c corpusCmd) ruleSources(path string) ([]policy.RuleSource, error) {
	entries, err := c.FS.ReadDir(path)
	if err != nil {
		raw, rerr := c.FS.ReadFile(path)
		if rerr != nil {
			return nil, rerr
		}
		return []policy.RuleSource{{Path: path, Raw: raw}}, nil
	}
	var out []policy.RuleSource
	for _, e := range entries {
		if e.IsDir() || !isRuleFile(e.Name()) {
			continue
		}
		p := filepath.Join(path, e.Name())
		raw, err := c.FS.ReadFile(p)
		if err != nil {
			return nil, err
		}
		out = append(out, policy.RuleSource{Path: p, Raw: raw})
	}
	return out, nil
}

func isRuleFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".yml", ".yaml":
		return true
	}
	return false
}

// printRule prints the row of one rule and the lines that failed. It reports
// whether the rule passed.
func (c corpusCmd) printRule(r policy.RuleReport) bool {
	id := r.ID
	if id == "" {
		id = r.File
	}
	if r.Err != nil {
		c.printf(c.Out, "cli.rules.row_error", "rule", id, "error", r.Err.Error())
		return false
	}
	bad := 0
	for _, x := range r.Examples {
		if !x.Pass {
			bad++
		}
	}
	if bad == 0 {
		c.printf(c.Out, "cli.rules.row_pass", "rule", id, "examples", strconv.Itoa(len(r.Examples)))
		return true
	}
	c.printf(c.Out, "cli.rules.row_fail", "rule", id, "failed", strconv.Itoa(bad), "examples", strconv.Itoa(len(r.Examples)))
	for _, x := range r.Examples {
		switch {
		case x.Pass:
		case x.Kind == policy.ExampleMatch:
			c.printf(c.Out, "cli.rules.example_match", "input", x.Input)
		default:
			c.printf(c.Out, "cli.rules.example_not_match", "input", x.Input)
		}
	}
	return false
}
