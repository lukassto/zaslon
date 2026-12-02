package policy

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// allowRule is the allow of a user policy. It names one exact command and
// argument vector, so it can only lower the verdict of that command, and only
// where no locked rule objects.
type allowRule struct {
	ruleMeta
	name    string
	args    []string
	expires time.Time
	now     func() time.Time
}

func buildAllowRule(spec *RuleSpec, d *deps) (Rule, error) {
	if spec.Verdict != Allow || len(spec.Exact) == 0 {
		return nil, errors.New("an allow rule needs verdict allow and exact")
	}
	for _, a := range spec.Exact {
		if strings.ContainsAny(a, "*?$`") {
			return nil, fmt.Errorf("exact argument %q contains a wildcard or expansion", a)
		}
	}
	meta, err := newMeta(spec, d, argvPlaceholders())
	if err != nil {
		return nil, err
	}
	meta.override = true
	r := &allowRule{ruleMeta: meta, name: lowerBase(spec.Exact[0]), args: spec.Exact[1:], now: d.now}
	if spec.Expires != "" {
		if r.expires, err = time.Parse(time.RFC3339, spec.Expires); err != nil {
			return nil, fmt.Errorf("expires: %w", err)
		}
	}
	return r, nil
}

// Evaluate implements [Rule].
func (r *allowRule) Evaluate(u *unit) Outcome {
	c := u.cmd
	if u.kind != unitCommand || c.Dynamic || len(c.DynamicArgs) > 0 || len(c.Wrappers) > 0 {
		return Outcome{}
	}
	if u.commandName() != r.name || !slices.Equal(c.Args, r.args) || r.expired() {
		return Outcome{}
	}
	mc := &matchCtx{u: u}
	return r.outcome(mc.fact)
}

// expired is true when the rule has an expiry that has passed or that cannot
// be checked because there is no clock.
func (r *allowRule) expired() bool {
	if r.expires.IsZero() {
		return false
	}
	if r.now == nil {
		return true
	}
	now := r.now()
	return now.IsZero() || now.After(r.expires)
}

// forExamples returns the rule without its expiry, so that its examples pass
// whatever day it is checked.
func (r *allowRule) forExamples() Rule {
	c := *r
	c.expires = time.Time{}
	return &c
}
