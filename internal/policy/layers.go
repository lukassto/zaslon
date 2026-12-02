package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
)

// Rule id prefixes of the policy layers.
const (
	userPrefix    = "user."
	projectPrefix = "project."
)

// addLayers appends the rules of the user and the project policy.
func (e *Engine) addLayers(reg Registry, d *deps, opts Options) error {
	ld := &ruleLoader{base: e, reg: reg, seen: map[string]struct{}{}, check: true}
	for _, r := range e.rules {
		ld.seen[r.ID()] = struct{}{}
	}
	if opts.UserPolicy != "" {
		raw, found, err := e.readPolicy(opts.UserPolicy)
		if err != nil {
			return err
		}
		if found {
			rules, err := e.policyRules(opts.UserPolicy, raw, ld, d, userPrefix, nil)
			if err != nil {
				return fmt.Errorf("policy: user policy: %w", err)
			}
			e.rules = append(e.rules, rules...)
		}
	}
	if opts.ProjectPolicy != "" {
		e.addProject(ld, d, opts)
	}
	return nil
}

// readPolicy reads a policy file. A missing file is not an error.
func (e *Engine) readPolicy(path string) ([]byte, bool, error) {
	raw, err := e.fs.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("policy: read policy: %w", err)
	}
	if len(raw) > e.cfg.Limits.MaxPolicyBytes {
		return nil, false, fmt.Errorf("policy: policy file %s is larger than %d bytes", path, e.cfg.Limits.MaxPolicyBytes)
	}
	return raw, true, nil
}

// addProject applies a project policy only when its hash is pinned. Any
// problem ignores the whole file and says why.
func (e *Engine) addProject(ld *ruleLoader, d *deps, opts Options) {
	raw, found, err := e.readPolicy(opts.ProjectPolicy)
	if err != nil {
		e.note(e.msgs.projectInvalid, map[string]string{"hash": "unknown", "detail": err.Error()})
		return
	}
	if !found {
		return
	}
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	if opts.Trust == nil || !opts.Trust.Pinned(hash) {
		e.note(e.msgs.projectUnpinned, map[string]string{"hash": hash})
		return
	}
	var ignored []string
	rules, err := e.policyRules(opts.ProjectPolicy, raw, ld, d, projectPrefix, &ignored)
	if err != nil {
		e.note(e.msgs.projectInvalid, map[string]string{"hash": hash, "detail": err.Error()})
		return
	}
	for _, id := range ignored {
		e.note(e.msgs.projectAllowIgnore, map[string]string{"rule": id})
	}
	e.rules = append(e.rules, rules...)
}

func (e *Engine) note(t Template, vals map[string]string) {
	e.notes = append(e.notes, t.render(func(n string) string { return vals[n] }, e.cfg.Limits.MaxPlaceholderBytes))
}

// policyRules decodes, validates and builds the rules of a policy file. A
// non-nil dropped collects the ids of allow rules that the layer may not use.
func (e *Engine) policyRules(path string, raw []byte, ld *ruleLoader, d *deps, prefix string, dropped *[]string) ([]Rule, error) {
	pf, err := decodePolicyFile(path, raw)
	if err != nil {
		return nil, err
	}
	if len(pf.Rules) > e.cfg.Limits.MaxRulesPerPolicy {
		return nil, fmt.Errorf("policy file has more than %d rules", e.cfg.Limits.MaxRulesPerPolicy)
	}
	if err := checkMonitor(pf.Monitor); err != nil {
		return nil, err
	}
	sd := d.scoped(pf.Lists)
	var rules []Rule
	for i := range pf.Rules {
		spec := &pf.Rules[i]
		if dropped != nil && layerMayNotUse(spec) {
			*dropped = append(*dropped, spec.ID)
			continue
		}
		if err := e.checkKind(spec); err != nil {
			return nil, err
		}
		r, err := ld.build(sd, spec, prefix)
		if err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	// Collected only after every rule built, so a file that is ignored as a
	// whole contributes no monitored rules either.
	e.monitor = append(e.monitor, pf.Monitor...)
	return rules, nil
}

// monitorRef is the shape of a monitor entry: a rule id or a pack with ".*".
var monitorRef = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_*-]+)*$`)

func checkMonitor(refs []string) error {
	for _, r := range refs {
		if !monitorRef.MatchString(r) {
			return fmt.Errorf("monitor entry %q is not a rule id or a pack such as git.*", r)
		}
	}
	return nil
}

// MonitorRules returns the rule ids and packs that the applied user and
// project policy files ask to be observed only. A project file counts only
// when it is pinned, like every other part of it.
func (e *Engine) MonitorRules() []string { return append([]string(nil), e.monitor...) }

// checkKind keeps policy files to the kinds the config allows, and an allow
// to the exact kind.
func (e *Engine) checkKind(spec *RuleSpec) error {
	if spec.Redirect.IsSet() {
		return fmt.Errorf("rule %s: redirect is allowed in built-in rules only", spec.ID)
	}
	kind := spec.Kind
	if kind == "" {
		kind = defaultKind
		if spec.Verdict == Allow && spec.EscalateTo == "" {
			kind = "allow_exact"
			spec.Kind = kind
		}
	}
	if !containsString(e.cfg.PolicyKinds, kind) {
		return fmt.Errorf("rule %s: kind %q is not allowed in a policy file", spec.ID, kind)
	}
	if spec.Verdict == Allow && spec.EscalateTo == "" && kind != "allow_exact" {
		return fmt.Errorf("rule %s: an allow must use kind allow_exact with an exact command", spec.ID)
	}
	return nil
}

// layerMayNotUse reports whether a rule would allow something: a project
// policy may only ask or deny. An allow that only escalates never allows.
func layerMayNotUse(spec *RuleSpec) bool {
	return (spec.Verdict == Allow && spec.EscalateTo == "") || spec.Kind == "allow_exact" || spec.RelaxTo != ""
}
