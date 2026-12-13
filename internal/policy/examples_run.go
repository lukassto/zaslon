package policy

import (
	"fmt"
	"strings"
)

// Kinds of an inline example.
const (
	ExampleMatch    = "match"
	ExampleNotMatch = "not_match"
)

// ExampleResult is the outcome of one inline example.
type ExampleResult struct {
	// Kind is [ExampleMatch] or [ExampleNotMatch].
	Kind  string
	Input string
	// Pass is true when the rule behaved as the example says.
	Pass bool
}

// RuleSource is one policy file to check: its path for messages and its bytes.
type RuleSource struct {
	Path string
	Raw  []byte
}

// RuleReport is the result of checking one rule of a policy file.
type RuleReport struct {
	// File is the path of the policy file the rule came from.
	File string
	// ID is the rule id, empty when the file itself could not be read.
	ID string
	// Err is a load error: schema, id, kind, missing examples. The examples
	// were not run then.
	Err      error
	Examples []ExampleResult
}

// Passed reports whether the rule loaded and every example passed.
func (r RuleReport) Passed() bool {
	if r.Err != nil {
		return false
	}
	for _, x := range r.Examples {
		if !x.Pass {
			return false
		}
	}
	return true
}

// CheckRules loads policy files like a user or project policy and runs every
// inline example of every rule against the real engine, the built-in packs
// included, and reports each rule. A rule without at least one match and one
// not_match example is a load error. Rule ids must start with "user." or
// "project." and be unique across the built-in packs and the files. The
// policy layers named in opts are not loaded, only the files given.
func CheckRules(opts Options, files []RuleSource) ([]RuleReport, error) {
	opts.UserPolicy, opts.ProjectPolicy, opts.Lookup = "", "", Lookup{}
	b, err := newBaseEngine(opts)
	if err != nil {
		return nil, err
	}
	base, d := b.engine, b.deps
	if err := base.loadRules(b.opts.Registry, d, b.opts); err != nil {
		return nil, err
	}
	ld := &ruleLoader{base: base, reg: b.opts.Registry, seen: map[string]struct{}{}, scoped: true}
	for _, r := range base.rules {
		ld.seen[r.ID()] = struct{}{}
	}
	var out []RuleReport
	for _, f := range files {
		out = append(out, base.checkFile(f, ld, d)...)
	}
	return out, nil
}

// checkFile reports the rules of one file. A file that cannot be decoded
// yields one report without an id.
func (e *Engine) checkFile(f RuleSource, ld *ruleLoader, d *deps) []RuleReport {
	if len(f.Raw) > e.cfg.Limits.MaxPolicyBytes {
		return []RuleReport{{File: f.Path, Err: fmt.Errorf("policy file %s is larger than %d bytes", f.Path, e.cfg.Limits.MaxPolicyBytes)}}
	}
	pf, err := decodePolicyFile(f.Path, f.Raw)
	if err != nil {
		return []RuleReport{{File: f.Path, Err: err}}
	}
	if len(pf.Rules) > e.cfg.Limits.MaxRulesPerPolicy {
		return []RuleReport{{File: f.Path, Err: fmt.Errorf("policy file has more than %d rules", e.cfg.Limits.MaxRulesPerPolicy)}}
	}
	file, err := scopeOf(pf.AppliesIn, pf.NotAppliesIn)
	if err != nil {
		return []RuleReport{{File: f.Path, Err: err}}
	}
	auth := AuthorityUser
	if len(pf.Rules) > 0 && strings.HasPrefix(pf.Rules[0].ID, projectPrefix) {
		auth = AuthorityProject
	}
	if err := e.declareFacts(pf.FileFacts, auth); err != nil {
		return []RuleReport{{File: f.Path, Err: err}}
	}
	sd := d.scoped(pf.Lists)
	reports := make([]RuleReport, 0, len(pf.Rules))
	for i := range pf.Rules {
		reports = append(reports, e.checkRule(f.Path, &pf.Rules[i], ld, sd, file))
	}
	return reports
}

func (e *Engine) checkRule(path string, spec *RuleSpec, ld *ruleLoader, d *deps, file *scope) RuleReport {
	rep := RuleReport{File: path, ID: spec.ID}
	prefix := userPrefix
	if strings.HasPrefix(spec.ID, projectPrefix) {
		prefix = projectPrefix
	}
	if err := e.checkKind(spec); err != nil {
		rep.Err = err
		return rep
	}
	r, err := ld.buildIn(d, spec, prefix, file)
	if err != nil {
		rep.Err = err
		return rep
	}
	rep.Examples, rep.Err = e.runExamples(r, spec)
	return rep
}
