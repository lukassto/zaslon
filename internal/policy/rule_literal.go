package policy

import (
	"errors"
	"strings"
)

// secretLiteralRule asks or denies when the command line or the URL of a call
// holds a secret literal of a format with a fixed provider prefix, such as a
// GitLab or GitHub token in a curl header. The catalogue decides what counts,
// see internal/secrets Literals. Only the input unit asks, so a call is
// scanned once. The text of a file a tool writes is not scanned: test fixtures
// and documentation hold fake tokens, and the rule is about a token that is
// used or sent, not stored.
type secretLiteralRule struct {
	ruleMeta
}

func literalPlaceholders() []string { return []string{"cmd", "tool", "name"} }

func buildSecretLiteralRule(spec *RuleSpec, d *deps) (Rule, error) {
	if spec.Verdict == Allow {
		return nil, errors.New("a secret literal rule must ask or deny")
	}
	meta, err := newMeta(spec, d, literalPlaceholders())
	if err != nil {
		return nil, err
	}
	return &secretLiteralRule{ruleMeta: meta}, nil
}

// Evaluate implements [Rule].
func (r *secretLiteralRule) Evaluate(u *unit) Outcome {
	if u.kind != unitInput || u.creds == nil {
		return Outcome{}
	}
	m, ok := u.creds.Literal(literalText(u.call, u.cfg.Limits.MaxCommandBytes))
	if !ok {
		return Outcome{}
	}
	return r.outcome(func(name string) string {
		switch name {
		case "cmd":
			return u.subject()
		case "tool":
			return u.call.Tool
		case "name":
			return m.Rule
		default:
			return ""
		}
	})
}

// literalText joins the command and the URL of a call, the two places where a
// token is used or sent.
func literalText(c *Call, maxBytes int) string {
	var b strings.Builder
	for _, s := range []string{c.Command, c.URL} {
		if s == "" || b.Len() >= maxBytes {
			continue
		}
		b.WriteString(s)
		b.WriteByte('\n')
	}
	return b.String()
}
