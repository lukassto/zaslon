package policy

import (
	"errors"
	"fmt"
	"strings"
)

// matcherBuilder turns the fields of a spec that concern one aspect into a
// matcher, or nil when the spec does not use that aspect.
type matcherBuilder func(spec *RuleSpec, d *deps) ([]matcher, error)

func matcherBuilders() []matcherBuilder {
	return []matcherBuilder{
		buildToolsMatcher, buildCommandsMatcher, buildWrappersMatcher, buildCommandsNone, buildArgsNotExact, buildWordsMatcher,
		buildVerbMatcher, buildFlagsAny, buildFlagsAll, buildFlagsNone, buildFlagsRepeated,
		buildOperandsAny, buildOperandsNone, buildOperandsAll, buildOperandsMax, buildOperandLast, buildOperandFirst, buildStdinAny, buildAssignsAny, buildAssignsNone, buildAssignsUnknown, buildWrapperOpts, buildTargetMatcher, buildLastClassNone,
		buildHostsAny, buildHostsOther, buildHostClass, buildURLPiece, buildPathsAny, buildPathsNone,
		buildPathClass, buildInputPattern,
	}
}

func buildMatchers(spec *RuleSpec, d *deps) ([]matcher, error) {
	var out []matcher
	for _, b := range matcherBuilders() {
		m, err := b(spec, d)
		if err != nil {
			return nil, err
		}
		out = append(out, m...)
	}
	return out, nil
}

func buildToolsMatcher(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.Tools) == 0 {
		return nil, nil
	}
	set, err := d.expandSet(spec.Tools, false)
	if err != nil {
		return nil, err
	}
	for alias, target := range d.cfg.ToolAliases {
		if _, ok := set[target]; ok {
			set[alias] = struct{}{}
		}
	}
	return one(toolsMatcher{set: set}, nil)
}

func buildCommandsMatcher(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.Commands) == 0 {
		return nil, nil
	}
	set, err := d.expandSet(spec.Commands, true)
	return one(commandsMatcher{set: set}, err)
}

func buildWrappersMatcher(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.Wrappers) == 0 {
		return nil, nil
	}
	set, err := d.expandSet(spec.Wrappers, true)
	return one(wrappersMatcher{set: set}, err)
}

func buildWordsMatcher(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.Words) == 0 {
		return nil, nil
	}
	w, err := d.expand(spec.Words)
	return one(wordsMatcher{pats: lowerIf(spec.CaseInsensitive, w), ci: spec.CaseInsensitive}, err)
}

func buildVerbMatcher(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.VerbAny) == 0 {
		return nil, nil
	}
	if len(spec.Words) > 0 {
		return nil, errors.New("verb_any and words are exclusive")
	}
	set, err := d.expandSet(spec.VerbAny, false)
	return one(verbMatcher{set: set}, err)
}

func buildFlagsAny(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.FlagsAny) == 0 {
		if len(spec.FlagValuesAny) > 0 {
			return nil, errors.New("flag_values_any needs flags_any")
		}
		return nil, nil
	}
	f, err := d.expand(spec.FlagsAny)
	if err != nil {
		return nil, err
	}
	v, err := d.expand(spec.FlagValuesAny)
	if err != nil {
		return nil, err
	}
	n, err := d.expand(spec.FlagValuesNone)
	ci := spec.CaseInsensitive
	return one(flagsAnyMatcher{flags: f, valuePats: lowerIf(ci, v), valueNone: lowerIf(ci, n), ci: ci}, err)
}

func buildFlagsAll(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.FlagsAll) == 0 {
		return nil, nil
	}
	f, err := d.expand(spec.FlagsAll)
	return one(flagsAllMatcher{flags: f}, err)
}

func buildFlagsNone(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.FlagsNone) == 0 {
		return nil, nil
	}
	f, err := d.expand(spec.FlagsNone)
	return one(flagsNoneMatcher{flags: f}, err)
}

func buildFlagsRepeated(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.FlagsRepeatedAny) == 0 {
		return nil, nil
	}
	f, err := d.expand(spec.FlagsRepeatedAny)
	return one(flagsRepeatedMatcher{flags: f}, err)
}

func buildOperandsAny(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.OperandsAny) == 0 && !spec.DynamicOperand {
		return nil, nil
	}
	p, err := d.expand(spec.OperandsAny)
	ci := spec.CaseInsensitive
	return one(operandsAnyMatcher{pats: lowerIf(ci, p), dynamic: spec.DynamicOperand, ci: ci}, err)
}

func buildOperandsAll(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.OperandsAll) == 0 {
		return nil, nil
	}
	p, err := d.expand(spec.OperandsAll)
	return one(operandsAllMatcher{pats: lowerIf(spec.CaseInsensitive, p), ci: spec.CaseInsensitive}, err)
}

func buildOperandLast(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.OperandLastAny) == 0 {
		return nil, nil
	}
	p, err := d.expand(spec.OperandLastAny)
	return one(operandLastMatcher{pats: lowerIf(spec.CaseInsensitive, p), ci: spec.CaseInsensitive}, err)
}

func buildOperandFirst(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.OperandFirstAny) == 0 && len(spec.OperandFirstNone) == 0 {
		return nil, nil
	}
	pats, err := d.expand(spec.OperandFirstAny)
	if err != nil {
		return nil, err
	}
	exempt, err2 := d.expand(spec.OperandFirstNone)
	if err2 != nil {
		return nil, err2
	}
	return one(operandFirstMatcher{pats: lowerIf(spec.CaseInsensitive, pats), exempt: lowerIf(spec.CaseInsensitive, exempt), ci: spec.CaseInsensitive}, err)
}

func buildStdinAny(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.StdinAny) == 0 {
		if len(spec.StdinNone) > 0 {
			return nil, errors.New("stdin_none needs stdin_any")
		}
		return nil, nil
	}
	p, err := d.expand(spec.StdinAny)
	if err != nil {
		return nil, err
	}
	none, err := d.expand(spec.StdinNone)
	ci := spec.CaseInsensitive
	return one(stdinAnyMatcher{pats: lowerIf(ci, p), none: lowerIf(ci, none), ci: ci}, err)
}

func buildAssignsAny(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.AssignsAny) == 0 {
		return nil, nil
	}
	p, err := d.expand(spec.AssignsAny)
	return one(assignsAnyMatcher{pats: lowerIf(spec.CaseInsensitive, p), ci: spec.CaseInsensitive}, err)
}

func buildAssignsUnknown(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.AssignsUnknown) == 0 {
		return nil, nil
	}
	p, err := d.expand(spec.AssignsUnknown)
	return one(assignsUnknownMatcher{pats: lowerIf(spec.CaseInsensitive, p), ci: spec.CaseInsensitive}, err)
}

func buildAssignsNone(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.AssignsNone) == 0 {
		return nil, nil
	}
	p, err := d.expand(spec.AssignsNone)
	return one(assignsNoneMatcher{pats: lowerIf(spec.CaseInsensitive, p), ci: spec.CaseInsensitive}, err)
}

// buildWrapperOpts builds the matcher of the wrapper option fields. When
// wrappers_any is set they read only the options of those wrappers, and
// wrappersMatcher already requires the command to come from one of them.
func buildWrapperOpts(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.WrapperFlagsAny) == 0 && len(spec.WrapperFlagValuesAny) == 0 {
		return nil, nil
	}
	m := wrapperOptsMatcher{ci: spec.CaseInsensitive}
	var err error
	if len(spec.Wrappers) > 0 {
		if m.wrappers, err = d.expandSet(spec.Wrappers, true); err != nil {
			return nil, err
		}
	}
	if m.flags, err = d.expand(spec.WrapperFlagsAny); err != nil {
		return nil, err
	}
	vals, err := d.expand(spec.WrapperFlagValuesAny)
	if err != nil {
		return nil, err
	}
	for _, v := range vals {
		m.values = append(m.values, normaliseOptionPattern(v))
	}
	m.flags, m.values = lowerIf(m.ci, m.flags), lowerIf(m.ci, m.values)
	return []matcher{m}, nil
}

func buildOperandsNone(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.OperandsNone) == 0 {
		return nil, nil
	}
	p, err := d.expand(spec.OperandsNone)
	return one(operandsNoneMatcher{pats: lowerIf(spec.CaseInsensitive, p), ci: spec.CaseInsensitive}, err)
}

func buildOperandsMax(spec *RuleSpec, _ *deps) ([]matcher, error) {
	if spec.OperandsMax == nil {
		return nil, nil
	}
	return one(operandsMaxMatcher{max: *spec.OperandsMax}, nil)
}

func buildTargetMatcher(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.TargetClassAny) == 0 {
		return nil, nil
	}
	set, err := d.expandSet(spec.TargetClassAny, false)
	if err != nil {
		return nil, err
	}
	for c := range set {
		if severity(c) >= len(targetClassNames()) && !containsString(sessionClassNames(), c) {
			return nil, fmt.Errorf("unknown target class %q", c)
		}
	}
	return one(targetMatcher{classes: set, model: d.targets}, nil)
}

func buildLastClassNone(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.OperandLastClassNone) == 0 {
		return nil, nil
	}
	set, err := d.expandSet(spec.OperandLastClassNone, false)
	if err != nil {
		return nil, err
	}
	for c := range set {
		if severity(c) >= len(targetClassNames()) {
			return nil, fmt.Errorf("unknown target class %q", c)
		}
	}
	return one(lastClassNoneMatcher{inner: targetMatcher{classes: set, model: d.targets}}, nil)
}

func buildHostsAny(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.HostsAny) == 0 {
		return nil, nil
	}
	p, err := d.expand(spec.HostsAny)
	return one(hostsAnyMatcher{pats: p, bare: spec.BareHosts}, err)
}

func buildHostsOther(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.HostsOther) == 0 {
		return nil, nil
	}
	p, err := d.expand(spec.HostsOther)
	return one(hostsOtherMatcher{pats: p, bare: spec.BareHosts, noHostIsIt: spec.NoHostIsRemote, unknown: d.cfg.Messages.UnknownHost}, err)
}

func buildHostClass(spec *RuleSpec, _ *deps) ([]matcher, error) {
	if len(spec.HostClassAny) == 0 {
		return nil, nil
	}
	m := hostClassMatcher{bare: spec.BareHosts}
	for _, c := range spec.HostClassAny {
		if c != hostClassPublicIP {
			return nil, fmt.Errorf("unknown host class %q", c)
		}
		m.publicIP = true
	}
	return []matcher{m}, nil
}

func buildURLPiece(spec *RuleSpec, _ *deps) ([]matcher, error) {
	if spec.URLPieceMin == 0 {
		return nil, nil
	}
	if spec.URLPieceMin < 0 {
		return nil, errors.New("url_piece_min must not be negative")
	}
	return []matcher{urlPieceMatcher{minLen: spec.URLPieceMin}}, nil
}

func buildPathsAny(spec *RuleSpec, d *deps) ([]matcher, error) {
	return buildPaths(spec.PathsAny, spec.Access, false, spec.ID, d)
}

func buildPathsNone(spec *RuleSpec, d *deps) ([]matcher, error) {
	return buildPaths(spec.PathsNone, spec.Access, true, "", d)
}

func buildPaths(items []string, access string, negate bool, rule string, d *deps) ([]matcher, error) {
	if len(items) == 0 {
		return nil, nil
	}
	if access != "" && access != "read" && access != "write" && access != "any" {
		return nil, fmt.Errorf("access must be read, write or any, got %q", access)
	}
	l, err := d.expand(items)
	if err != nil {
		return nil, err
	}
	pats := make([]pathPat, len(l))
	for i, p := range l {
		if err := checkScratchPlaceholder(p); err != nil {
			return nil, err
		}
		pats[i] = compilePathPat(p, d.fold)
	}
	return one(pathsMatcher{pats: pats, access: access, negate: negate, rule: rule}, nil)
}

// one wraps a single matcher, keeping the builders free of typed nil values.
func one(m matcher, err error) ([]matcher, error) {
	if err != nil {
		return nil, err
	}
	return []matcher{m}, nil
}

// lowerIf lower-cases patterns for a case-insensitive rule.
func lowerIf(ci bool, pats []string) []string {
	if !ci {
		return pats
	}
	out := make([]string, len(pats))
	for i, p := range pats {
		out[i] = strings.ToLower(p)
	}
	return out
}

func buildCommandsNone(spec *RuleSpec, d *deps) ([]matcher, error) {
	if len(spec.CommandsNone) == 0 {
		return nil, nil
	}
	set, err := d.expandSet(spec.CommandsNone, true)
	return one(commandsNoneMatcher{set: set}, err)
}

func buildArgsNotExact(spec *RuleSpec, _ *deps) ([]matcher, error) {
	if len(spec.ArgsNotExact) == 0 {
		return nil, nil
	}
	return one(argsNotExactMatcher{vectors: spec.ArgsNotExact}, nil)
}
