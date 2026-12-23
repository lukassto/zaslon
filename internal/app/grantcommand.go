package app

import (
	"errors"
	"time"

	"github.com/lukassto/zaslon/internal/grant"
)

// GrantRuleError says that a command grant may not lower the ask of a rule: it
// guards the guard, a secret or a credential, it is locked, or it is not a rule
// at all.
type GrantRuleError struct{ Rule string }

func (e *GrantRuleError) Error() string {
	return "app: a command grant can never lower the ask of " + e.Rule
}

// ErrGrantNoRule means a command grant names no rule.
var ErrGrantNoRule = errors.New("app: a command grant needs the rule it lowers")

// CommandGrantRequest is what a person asks for with `grant add --command`.
type CommandGrantRequest struct {
	// Project is the project directory as typed.
	Project string
	// Pattern is a shape pattern, or with Exact one command, already checked to
	// be one plain command by the caller.
	Pattern string
	Exact   bool
	// Rule is the rule whose ask the grant lowers.
	Rule string
	// TTL is the lifetime, zero for the default. It is ignored with Forever.
	TTL     time.Duration
	Forever bool
}

// PrepareCommand checks a request without changing anything: the project, the
// pattern, the rule and the lifetime. Its error is a [*grant.ScopeError], a
// [*grant.PatternError], a [*GrantRuleError] or a [*grant.ExpiryError].
func (s GrantService) PrepareCommand(req CommandGrantRequest) (GrantPlan, error) {
	scope, err := s.Config.ResolveScope(req.Project, s.Scope)
	if err != nil {
		return GrantPlan{}, err
	}
	check := s.Config.CheckShapePattern
	if req.Exact {
		check = s.Config.CheckExactCommand
	}
	pattern, err := check(req.Pattern)
	if err != nil {
		return GrantPlan{}, err
	}
	if req.Rule == "" {
		return GrantPlan{}, ErrGrantNoRule
	}
	if s.RuleOK == nil || !s.RuleOK(req.Rule) {
		return GrantPlan{}, &GrantRuleError{Rule: req.Rule}
	}
	plan := GrantPlan{Scope: scope, Kind: grant.KindCommand, Pattern: pattern, Exact: req.Exact, Rule: req.Rule, Rules: []string{req.Rule}, Forever: req.Forever}
	if !req.Forever {
		if plan.TTL, err = s.Config.ClampCommandExpiry(req.TTL); err != nil {
			return GrantPlan{}, err
		}
	}
	return plan, nil
}
