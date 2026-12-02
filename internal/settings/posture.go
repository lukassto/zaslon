package settings

import (
	"encoding/json"
	"slices"
	"strings"
)

// Setting is one value together with the scope it came from. Set is false
// when no source sets the key.
type Setting[T any] struct {
	Value T
	Set   bool
	Scope Scope
}

// WideRule is an allow rule that approves a whole class of calls.
type WideRule struct {
	Rule  string
	Scope Scope
}

// Sandbox is the effective sandbox configuration of the host.
type Sandbox struct {
	Enabled           Setting[bool]
	FailIfUnavailable Setting[bool]
	// AllowUnsandboxed defaults to true in the host: a failed command may be
	// retried outside the sandbox.
	AllowUnsandboxed Setting[bool]
	AutoAllowBash    Setting[bool]
	FilesystemOff    Setting[bool]
	NetworkStrict    Setting[bool]
	ExcludedCommands []string
	AllowWrite       []string
	DenyWrite        []string
	AllowRead        []string
	DenyRead         []string
	AllowedDomains   []string
	DeniedDomains    []string
}

// Posture is what the host itself enforces or skips, read from every
// settings source. A text hook cannot see these, so the doctor reports them.
type Posture struct {
	Sandbox             Sandbox
	DefaultMode         Setting[string]
	WideAllow           []WideRule
	EnableAllProjectMcp Setting[bool]
	SkipDangerousPrompt Setting[bool]
	// Unreadable lists sources that could not be parsed. They are reported
	// by the hook analysis already, so they only explain a gap here.
	Unreadable []string
}

// ReadPosture merges the sources in the order given, which is the order of
// precedence: a later scalar wins, lists are joined as the host does.
func (c *Config) ReadPosture(sources []Source) Posture {
	var p Posture
	for _, s := range sources {
		if !s.Exists() {
			continue
		}
		doc, err := object(s.Data)
		if err != nil {
			p.Unreadable = append(p.Unreadable, s.Path)
			continue
		}
		c.mergePosture(&p, s.Scope, doc)
	}
	p.Sandbox.ExcludedCommands = uniq(p.Sandbox.ExcludedCommands)
	return p
}

func (c *Config) mergePosture(p *Posture, scope Scope, doc map[string]json.RawMessage) {
	if perm, err := object(doc["permissions"]); err == nil {
		c.mergePermissions(p, scope, perm)
	}
	if sb, err := object(doc["sandbox"]); err == nil {
		mergeSandbox(&p.Sandbox, scope, sb)
	}
	set(&p.EnableAllProjectMcp, scope, doc["enableAllProjectMcpServers"])
	if slices.Contains(c.Posture.SkipPromptScopes, scope) {
		set(&p.SkipDangerousPrompt, scope, doc["skipDangerousModePermissionPrompt"])
	}
}

func (c *Config) mergePermissions(p *Posture, scope Scope, perm map[string]json.RawMessage) {
	var mode Setting[string]
	if set(&mode, scope, perm["defaultMode"]); mode.Set {
		// The host ignores a bypass mode from a scope that is not trusted
		// for it, so the posture must not report it either.
		if !c.Posture.isBypass(mode.Value) || slices.Contains(c.Posture.BypassScopes, scope) {
			p.DefaultMode = mode
		}
	}
	for _, rule := range stringList(perm["allow"]) {
		if c.wide(rule) {
			p.WideAllow = append(p.WideAllow, WideRule{Rule: rule, Scope: scope})
		}
	}
}

// IsBypassMode reports whether a permission mode skips prompts.
func (c *Config) IsBypassMode(mode string) bool { return c.Posture.isBypass(mode) }

// IsEditMode reports whether a permission mode accepts edits without asking.
func (c *Config) IsEditMode(mode string) bool { return slices.Contains(c.Posture.EditModes, mode) }

func mergeSandbox(s *Sandbox, scope Scope, doc map[string]json.RawMessage) {
	set(&s.Enabled, scope, doc["enabled"])
	set(&s.FailIfUnavailable, scope, doc["failIfUnavailable"])
	set(&s.AllowUnsandboxed, scope, doc["allowUnsandboxedCommands"])
	set(&s.AutoAllowBash, scope, doc["autoAllowBashIfSandboxed"])
	s.ExcludedCommands = append(s.ExcludedCommands, stringList(doc["excludedCommands"])...)
	if fsd, err := object(doc["filesystem"]); err == nil {
		set(&s.FilesystemOff, scope, fsd["disabled"])
		s.AllowWrite = append(s.AllowWrite, stringList(fsd["allowWrite"])...)
		s.DenyWrite = append(s.DenyWrite, stringList(fsd["denyWrite"])...)
		s.AllowRead = append(s.AllowRead, stringList(fsd["allowRead"])...)
		s.DenyRead = append(s.DenyRead, stringList(fsd["denyRead"])...)
	}
	if nw, err := object(doc["network"]); err == nil {
		set(&s.NetworkStrict, scope, nw["strictAllowlist"])
		s.AllowedDomains = append(s.AllowedDomains, stringList(nw["allowedDomains"])...)
		s.DeniedDomains = append(s.DeniedDomains, stringList(nw["deniedDomains"])...)
	}
}

// UnsandboxedAllowed is the effective allowUnsandboxedCommands: true unless
// a source sets it to false.
func (s Sandbox) UnsandboxedAllowed() bool {
	return !s.AllowUnsandboxed.Set || s.AllowUnsandboxed.Value
}

// wide reports whether an allow rule approves a whole class of calls: a
// whole tool, or a risky command with any arguments.
func (c *Config) wide(rule string) bool {
	name, content, ok := splitRule(rule)
	if !ok {
		return false
	}
	if slices.Contains(c.Posture.WideTools, name) && (content == "" || content == "*" || content == ":*") {
		return true
	}
	if !slices.Contains(c.Posture.ShellTools, name) {
		return false
	}
	cmd, all := anyArguments(content)
	return all && slices.Contains(c.Posture.RiskyCommands, cmd)
}

// splitRule cuts Tool(content) into its parts. A rule without parentheses
// has no content, a rule with an open parenthesis is malformed.
func splitRule(rule string) (name, content string, ok bool) {
	rule = strings.TrimSpace(rule)
	name, rest, found := strings.Cut(rule, "(")
	if !found {
		return rule, "", rule != ""
	}
	content, closed := strings.CutSuffix(rest, ")")
	return name, strings.TrimSpace(content), closed
}

// anyArguments recognises cmd:* and "cmd *", the two spellings of "this
// command with any arguments".
func anyArguments(content string) (cmd string, ok bool) {
	for _, suffix := range []string{":*", " *"} {
		if c, found := strings.CutSuffix(content, suffix); found {
			return c, !strings.ContainsAny(c, " *")
		}
	}
	return "", false
}

// set stores a decoded value when the key is present and of the right type.
func set[T any](dst *Setting[T], scope Scope, raw json.RawMessage) {
	if len(raw) == 0 {
		return
	}
	var v T
	if json.Unmarshal(raw, &v) != nil {
		return
	}
	*dst = Setting[T]{Value: v, Set: true, Scope: scope}
}

func stringList(raw json.RawMessage) []string {
	var out []string
	_ = json.Unmarshal(raw, &out)
	return out
}

func uniq(in []string) []string {
	slices.Sort(in)
	return slices.Compact(in)
}
