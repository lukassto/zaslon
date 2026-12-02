package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// convert maps the upstream rules to the data form: it drops the ones that
// cannot work on tool output and records why.
func convert(cfg tomlConfig, src []byte, version string) (spec.GenRules, error) {
	sum := sha256.Sum256(src)
	out := spec.GenRules{
		Source:      "gitleaks " + version,
		InputSHA256: hex.EncodeToString(sum[:]),
		Excluded:    []spec.Exclusion{},
		GlobalAllow: convertAllow(cfg.Allowlist),
	}
	policy := excludedByPolicy()
	for _, r := range cfg.Rules {
		if reason := exclusionReason(r, policy); reason != "" {
			out.Excluded = append(out.Excluded, spec.Exclusion{ID: r.ID, Reason: reason})
			continue
		}
		out.Rules = append(out.Rules, convertRule(r))
	}
	sort.Slice(out.Rules, func(i, j int) bool { return out.Rules[i].ID < out.Rules[j].ID })
	sort.Slice(out.Excluded, func(i, j int) bool { return out.Excluded[i].ID < out.Excluded[j].ID })
	if err := check(&out); err != nil {
		return out, err
	}
	return out, nil
}

func exclusionReason(r tomlRule, policy map[string]string) string {
	switch {
	case policy[r.ID] != "":
		return policy[r.ID]
	case r.Regex == "":
		return "no regex (file name rule)"
	case r.Path != "":
		return "scoped to a file path, which tool output does not carry"
	}
	if _, err := regexp.Compile(r.Regex); err != nil {
		return "regex does not compile with Go RE2"
	}
	return ""
}

func convertRule(r tomlRule) spec.Rule {
	rule := spec.Rule{
		ID: r.ID, Desc: r.Description, Pattern: r.Regex,
		Keywords: lowerAll(r.Keywords), Entropy: r.Entropy, Group: r.SecretGroup,
	}
	for _, a := range r.Allowlists {
		if !usable(a) {
			continue
		}
		if c := convertAllow(a); !isEmptyAllow(c) {
			rule.Allow = append(rule.Allow, c)
		}
	}
	return rule
}

func isEmptyAllow(a spec.Allow) bool {
	return len(a.Regexes)+len(a.SecretSHA256)+len(a.Stopwords) == 0
}

// check runs the full validation, including compiling every pattern, which the
// runtime skips for latency.
func check(g *spec.GenRules) error {
	if err := spec.ValidateRules(g, &spec.ExtraRules{}); err != nil {
		return fmt.Errorf("generated rules are invalid: %w", err)
	}
	if err := spec.CheckPatterns(g.Rules, &g.GlobalAllow); err != nil {
		return fmt.Errorf("generated rules do not compile: %w", err)
	}
	return nil
}
