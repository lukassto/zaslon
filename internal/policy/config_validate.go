package policy

import (
	"errors"
	"fmt"

	"github.com/lukassto/zaslon/internal/taint"
)

// messagePlaceholders lists, per message, the names the engine provides.
func messagePlaceholders() map[string][]string {
	return map[string][]string{
		"default_allow":         nil,
		"taint_escalated":       {"sources", "reason"},
		"user_allow_applied":    {"rule"},
		"project_unpinned":      {"hash", "path"},
		"project_invalid":       {"hash", "detail", "path"},
		"project_allow_ignored": {"rule"},
		"oversize_unit":         {"what"},
		"internal_error":        nil,
		"trace_truncated":       nil,
		"unknown_host":          nil,
	}
}

func (c *Config) messageTexts() map[string]string {
	m := c.Messages
	return map[string]string{
		"default_allow":         m.DefaultAllow,
		"taint_escalated":       m.TaintEscalated,
		"user_allow_applied":    m.UserAllowApplied,
		"project_unpinned":      m.ProjectUnpinned,
		"project_invalid":       m.ProjectInvalid,
		"project_allow_ignored": m.ProjectAllowIgnore,
		"oversize_unit":         m.OversizeUnit,
		"internal_error":        m.InternalError,
		"trace_truncated":       m.TraceTruncated,
		"unknown_host":          m.UnknownHost,
	}
}

func (c *Config) validate() error {
	if err := c.Limits.validate(); err != nil {
		return err
	}
	if _, err := parseTier(c.Taint.EscalateFrom); err != nil {
		return err
	}
	if len(c.Packs) == 0 || len(c.ShellTools) == 0 {
		return errors.New("policy: config needs packs and shell_tools")
	}
	if err := c.Context.ValidateFileFacts(); err != nil {
		return err
	}
	if err := c.Content.validate(); err != nil {
		return err
	}
	allowed := messagePlaceholders()
	for name, text := range c.messageTexts() {
		if text == "" {
			return fmt.Errorf("policy: message %s is empty", name)
		}
		if _, err := parseTemplate(text, allowed[name]); err != nil {
			return fmt.Errorf("policy: message %s: %w", name, err)
		}
	}
	return nil
}

func (l Limits) validate() error {
	vals := map[string]int{
		"max_command_bytes": l.MaxCommandBytes, "max_units": l.MaxUnits, "max_paths": l.MaxPaths,
		"max_path_bytes": l.MaxPathBytes, "max_code_bytes": l.MaxCodeBytes, "max_policy_bytes": l.MaxPolicyBytes, "max_policy_files": l.MaxPolicyFiles,
		"max_rules_per_policy": l.MaxRulesPerPolicy, "max_placeholder_bytes": l.MaxPlaceholderBytes,
		"max_trace_steps": l.MaxTraceSteps, "max_list_depth": l.MaxListDepth, "max_examples_per_rule": l.MaxExamplesPerRule,
		"max_redirect_operands": l.MaxRedirectOperands,
	}
	for name, v := range vals {
		if v <= 0 {
			return fmt.Errorf("policy: limit %s must be positive", name)
		}
	}
	return nil
}

// parseTier maps a tier name from the config to a taint tier.
func parseTier(name string) (taint.Tier, error) {
	for _, t := range []taint.Tier{taint.TierTrusted, taint.TierSemi, taint.TierUntrusted} {
		if t.String() == name {
			return t, nil
		}
	}
	return 0, fmt.Errorf("policy: unknown taint tier %q", name)
}
