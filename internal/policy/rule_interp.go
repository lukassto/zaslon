package policy

import (
	"errors"
	"fmt"
	"regexp"
)

// interpRule inspects the code string of an interpreter one-liner. Foreign
// code is never parsed, so the rule only looks for conservative signs:
// patterns from the data (network calls, deletion, dynamic execution) or a
// size over the configured limit. Paths named in the code are handled by the
// access rules, see [codeAccesses].
type interpRule struct {
	ruleMeta
	pats    []*regexp.Regexp
	maxCode int
	large   bool
}

func interpPlaceholders() []string { return []string{"cmd", "interpreter"} }

func buildInterpRule(spec *RuleSpec, d *deps) (Rule, error) {
	meta, err := newMeta(spec, d, interpPlaceholders())
	if err != nil {
		return nil, err
	}
	l, err := d.expand(spec.Patterns)
	if err != nil {
		return nil, err
	}
	large := spec.Check == "large"
	if spec.Check != "" && !large {
		return nil, fmt.Errorf("unknown interpreter check %q", spec.Check)
	}
	if len(l) == 0 && !large {
		return nil, errors.New("patterns or check: large is required")
	}
	r := &interpRule{ruleMeta: meta, maxCode: d.cfg.Limits.MaxCodeBytes, large: large}
	for _, p := range l {
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("pattern %q: %w", p, err)
		}
		r.pats = append(r.pats, re)
	}
	return r, nil
}

// Evaluate implements [Rule].
func (r *interpRule) Evaluate(u *unit) Outcome {
	if u.kind != unitCommand || u.cmd.Interpreter == "" || u.cmd.Code == "" {
		return Outcome{}
	}
	if !r.fires(u.cmd.Code) {
		return Outcome{}
	}
	return r.outcome(func(name string) string {
		if name == "interpreter" {
			return u.cmd.Interpreter
		}
		return u.commandName()
	})
}

func (r *interpRule) fires(code string) bool {
	if r.large && len(code) > r.maxCode {
		return true
	}
	for _, re := range r.pats {
		if re.MatchString(code) {
			return true
		}
	}
	return false
}
