package policy

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/lukassto/zaslon/internal/shell"
)

// interpRule inspects the code string of an interpreter one-liner. Foreign
// code is never parsed, so the rule only looks for conservative signs:
// patterns from the data (network calls, deletion, dynamic execution) or a
// size over the configured limit. Code patterns see the code without the text
// of strings and comments, plain patterns see it as written. The size check
// applies to code given on the command line only: a heredoc body is shown to
// the person as a block, which is how code is meant to be reviewed. Paths named in the code are handled by the
// access rules, see [codeAccesses].
type interpRule struct {
	ruleMeta
	pats  []*regexp.Regexp
	calls []*regexp.Regexp
	// gate and gateRaw, when set, must match as well: see [RuleSpec.CallsAny].
	gate    []*regexp.Regexp
	gateRaw []*regexp.Regexp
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
	cl, err := d.expand(spec.CodePatterns)
	if err != nil {
		return nil, err
	}
	g, err := d.expand(spec.CallsAny)
	if err != nil {
		return nil, err
	}
	gr, err := d.expand(spec.CallsAnyRaw)
	if err != nil {
		return nil, err
	}
	large := spec.Check == "large"
	if spec.Check != "" && !large {
		return nil, fmt.Errorf("unknown interpreter check %q", spec.Check)
	}
	if len(l)+len(cl) == 0 && !large {
		return nil, errors.New("patterns or check: large is required")
	}
	r := &interpRule{ruleMeta: meta, maxCode: d.cfg.Limits.MaxCodeBytes, large: large}
	if r.pats, err = compilePatterns(l); err != nil {
		return nil, err
	}
	if r.calls, err = compilePatterns(cl); err != nil {
		return nil, err
	}
	if r.gate, err = compilePatterns(g); err != nil {
		return nil, err
	}
	if r.gateRaw, err = compilePatterns(gr); err != nil {
		return nil, err
	}
	return r, nil
}

func compilePatterns(src []string) ([]*regexp.Regexp, error) {
	var out []*regexp.Regexp
	for _, p := range src {
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("pattern %q: %w", p, err)
		}
		out = append(out, re)
	}
	return out, nil
}

// Evaluate implements [Rule].
func (r *interpRule) Evaluate(u *unit) Outcome {
	if u.kind != unitCommand || u.cmd.Interpreter == "" || u.cmd.Code == "" {
		return Outcome{}
	}
	if !r.fires(u.cmd) {
		return Outcome{}
	}
	return r.outcome(func(name string) string {
		if name == "interpreter" {
			return u.cmd.Interpreter
		}
		return u.commandName()
	})
}

func (r *interpRule) fires(c *shell.Command) bool {
	if r.large && !c.CodeBlock && len(c.Code) > r.maxCode {
		return true
	}
	calls := c.CodeMasked
	if calls == "" {
		// Code that could not be masked is read as written, the stricter reading.
		calls = c.Code
	}
	if !r.startsProgram(c, calls) {
		return false
	}
	return matchAny(r.pats, c.Code) || matchAny(r.calls, calls)
}

// startsProgram reports whether the code passes the call gate of the rule. A
// rule without a gate always passes. The gate runs on the masked code, so a
// call word inside a string or comment does not open it, and an unmaskable
// code is matched as written, which opens it more often and never less.
func (r *interpRule) startsProgram(c *shell.Command, calls string) bool {
	if len(r.gate)+len(r.gateRaw) == 0 {
		return true
	}
	return matchAny(r.gate, calls) || matchAny(r.gateRaw, c.Code)
}

func matchAny(res []*regexp.Regexp, text string) bool {
	for _, re := range res {
		if re.MatchString(text) {
			return true
		}
	}
	return false
}
