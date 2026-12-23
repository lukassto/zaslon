package policy

import (
	"errors"
)

// argvRule is the general rule kind: it fires when all its matchers accept a
// unit. Command structure, hosts, path accesses and target classes are
// combined by the data, so most packs need no code of their own.
type argvRule struct {
	ruleMeta
	matchers []matcher
	style    argvStyle
	words    int
	gate     *ctxGate
}

func argvPlaceholders() []string {
	return []string{"cmd", "path", "host", "arg", "verb", "tool", "count", "branch", "kube", "profile", "unmerged", "overwritten"}
}

func buildArgvRule(spec *RuleSpec, d *deps) (Rule, error) {
	meta, err := newMeta(spec, d, argvPlaceholders())
	if err != nil {
		return nil, err
	}
	ms, err := buildMatchers(spec, d)
	if err != nil {
		return nil, err
	}
	if len(ms) == 0 {
		return nil, errors.New("rule has no matcher and would match everything")
	}
	style, err := styleOf(spec, d)
	if err != nil {
		return nil, err
	}
	r := &argvRule{ruleMeta: meta, matchers: ms, style: style, words: len(spec.Words) + boolInt(len(spec.VerbAny) > 0)}
	if hasContext(spec) {
		if r.gate, err = buildGate(spec, d); err != nil {
			return nil, err
		}
	}
	return r, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func styleOf(spec *RuleSpec, d *deps) (argvStyle, error) {
	vf, err := d.expandSet(spec.ValueFlags, false)
	if err != nil {
		return argvStyle{}, err
	}
	return argvStyle{valueFlags: vf, singleDashLong: spec.SingleDashLong, abbrev: d.abbrev}, nil
}

// Evaluate implements [Rule].
func (r *argvRule) Evaluate(u *unit) Outcome {
	mc := &matchCtx{u: u, style: r.style, words: r.words}
	if !matchAll(r.matchers, mc) {
		return Outcome{}
	}
	if r.gate != nil {
		return r.gate.apply(&r.ruleMeta, mc)
	}
	return r.outcome(mc.fact)
}
