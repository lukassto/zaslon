package policy

import (
	"errors"
	"fmt"
)

// contentRule turns the findings of one content analyser into a verdict. The
// analysers run once per call when the engine builds its units, see content.go,
// so the rule only picks the strictest finding of its check. The verdict of
// the rule is the one for a finding that asks; a finding can raise it to deny.
type contentRule struct {
	ruleMeta
	check   string
	details map[string]string
}

func contentPlaceholders() []string { return []string{"cmd", "path", "name", "detail"} }

func buildContentRule(spec *RuleSpec, d *deps) (Rule, error) {
	if spec.Verdict == Allow {
		return nil, errors.New("a content rule must ask or deny")
	}
	if _, ok := contentFactories()[spec.Check]; !ok {
		return nil, fmt.Errorf("unknown content check %q", spec.Check)
	}
	meta, err := newMeta(spec, d, contentPlaceholders())
	if err != nil {
		return nil, err
	}
	return &contentRule{ruleMeta: meta, check: spec.Check, details: d.cfg.Content.Details}, nil
}

// Evaluate implements [Rule].
func (r *contentRule) Evaluate(u *unit) Outcome {
	var best *contentFinding
	for i := range u.findings {
		f := &u.findings[i]
		if f.Check == r.check && (best == nil || rank(f.Verdict) > rank(best.Verdict)) {
			best = f
		}
	}
	if best == nil {
		return Outcome{}
	}
	return r.outcomeAs(best.Verdict, func(name string) string {
		switch name {
		case "path":
			return best.Path
		case "name":
			return best.Subject
		case "detail":
			return r.details[best.Class]
		default:
			return u.subject()
		}
	})
}
