package policy

import (
	"errors"
	"fmt"
	"strings"
)

// canaryRule judges a call against the decoy registry. It has three checks:
// "path" fires when a unit reads or writes a registered decoy file, "value"
// fires when the text of the call contains a decoy value in any encoding the
// registry detects, and "unreadable" asks when the registry cannot be read in
// full, so a damaged registry never turns into silence.
type canaryRule struct {
	ruleMeta
	check string
}

func canaryPlaceholders() []string { return []string{"cmd", "path", "ref", "tool"} }

func buildCanaryRule(spec *RuleSpec, d *deps) (Rule, error) {
	switch spec.Check {
	case checkPath, checkValue, checkUnreadable:
	default:
		return nil, fmt.Errorf("unknown canary check %q", spec.Check)
	}
	if spec.Verdict == Allow {
		return nil, errors.New("a canary rule must ask or deny")
	}
	meta, err := newMeta(spec, d, canaryPlaceholders())
	if err != nil {
		return nil, err
	}
	return &canaryRule{ruleMeta: meta, check: spec.Check}, nil
}

// Evaluate implements [Rule].
func (r *canaryRule) Evaluate(u *unit) Outcome {
	if u.canary == nil {
		return Outcome{}
	}
	path, refs := r.find(u)
	if len(refs) == 0 {
		return Outcome{}
	}
	o := r.outcome(func(name string) string {
		switch name {
		case "cmd":
			return u.subject()
		case "path":
			return path
		case "ref":
			return strings.Join(refs, ", ")
		case "tool":
			return u.call.Tool
		default:
			return ""
		}
	})
	if r.check != checkUnreadable {
		o.Refs = refs
	}
	return o
}

// Names of the checks of a canary rule.
const (
	checkPath       = "path"
	checkValue      = "value"
	checkUnreadable = "unreadable"
)

// find runs the check of the rule. It returns the path involved, if any, and
// the references of the decoys found. The unreadable check reports one empty
// reference, which only means that it fired.
func (r *canaryRule) find(u *unit) (string, []string) {
	switch r.check {
	case checkPath:
		return decoyAccess(u)
	case checkValue:
		return "", decoyValues(u)
	default:
		if u.kind == unitInput && registryUnreadable(u) {
			return "", []string{""}
		}
		return "", nil
	}
}

// decoyAccess returns the first path of the unit that is a decoy file and the
// reference of that decoy. The path is checked as written and with symbolic
// links resolved.
func decoyAccess(u *unit) (string, []string) {
	if u.kind != unitFile && u.kind != unitCommand {
		return "", nil
	}
	for _, a := range u.accesses() {
		for _, v := range u.env.variants(a.path) {
			if ref, ok := u.canary.Check(v); ok {
				return a.path, []string{ref}
			}
		}
	}
	return "", nil
}

// decoyValues returns the distinct references of the decoys whose values
// appear in the call text. Only the input unit asks, so a call is scanned once.
func decoyValues(u *unit) []string {
	if u.kind != unitInput {
		return nil
	}
	var refs []string
	for _, h := range u.canary.Match(callText(u.call, u.cfg.Limits.MaxCommandBytes)) {
		if !containsString(refs, h.Ref) {
			refs = append(refs, h.Ref)
		}
	}
	return refs
}
