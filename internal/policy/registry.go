package policy

import "fmt"

// Factory builds a rule from its data. It validates the spec fields its kind
// uses and rejects the ones it does not.
type Factory func(spec *RuleSpec, d *deps) (Rule, error)

// KindDef is one rule kind: how to build it and which placeholders its texts
// may use.
type KindDef struct {
	Build        Factory
	Placeholders []string
}

// Registry maps a rule kind name to its definition. Kinds are the Go types
// of rules, the data selects and parameterises them.
type Registry map[string]KindDef

// defaultKind is the kind of a rule that names none.
const defaultKind = "argv"

// DefaultRegistry returns the built-in rule kinds. It is a function, not a
// variable, so that nothing global can be changed behind the engine's back.
func DefaultRegistry() Registry {
	return Registry{
		"argv":           {Build: buildArgvRule, Placeholders: argvPlaceholders()},
		"pipe_exec":      {Build: buildPipeRule, Placeholders: pipePlaceholders()},
		"secret_pipe":    {Build: buildSecretPipeRule, Placeholders: pipePlaceholders()},
		"credential":     {Build: buildCredentialRule, Placeholders: credentialPlaceholders()},
		"interpreter":    {Build: buildInterpRule, Placeholders: interpPlaceholders()},
		"fail_closed":    {Build: buildFailClosedRule, Placeholders: failClosedPlaceholders()},
		"canary":         {Build: buildCanaryRule, Placeholders: canaryPlaceholders()},
		"secret_literal": {Build: buildSecretLiteralRule, Placeholders: literalPlaceholders()},
		"evasion":        {Build: buildEvasionRule, Placeholders: evasionPlaceholders()},
		"allow_exact":    {Build: buildAllowRule, Placeholders: argvPlaceholders()},
		"content":        {Build: buildContentRule, Placeholders: contentPlaceholders()},
	}
}

// build constructs one rule through the registry.
func (r Registry) build(spec *RuleSpec, d *deps) (Rule, error) {
	kind := spec.Kind
	if kind == "" {
		kind = defaultKind
	}
	def, ok := r[kind]
	if !ok {
		return nil, fmt.Errorf("policy: rule %s: unknown kind %q", spec.ID, kind)
	}
	spec.Kind = kind
	if kind != defaultKind && hasContext(spec) {
		return nil, fmt.Errorf("policy: rule %s: context fields need kind %s", spec.ID, defaultKind)
	}
	rule, err := def.Build(spec, d)
	if err != nil {
		return nil, fmt.Errorf("policy: rule %s: %w", spec.ID, err)
	}
	return rule, nil
}
