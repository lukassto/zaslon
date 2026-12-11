package mcp

import (
	"errors"
	"fmt"
)

// Rule ids of the answers of this package.
const (
	RuleRule          = "mcp.rule"
	RuleServerDefault = "mcp.server-default"
	RuleUnknownServer = "mcp.unknown-server"
)

// Layer is the bytes of one policy file.
type Layer struct {
	// Name is shown in errors, for example the path.
	Name string
	Data []byte
	// Tighten marks a layer that can only make the policy stricter, as the
	// file of a project does.
	Tighten bool
}

// Policy decides about MCP tool names. Build it with [Load].
type Policy struct {
	s   Settings
	cat *Catalog
}

// Load merges the embedded defaults and the layers, lowest first. A layer
// that does not parse or validate is an error and names the layer.
func Load(cat *Catalog, layers ...Layer) (*Policy, error) {
	var base Settings
	if err := decodeStrict(defaultsYAML, &base); err != nil {
		return nil, fmt.Errorf("mcp defaults: %w", err)
	}
	if err := base.validate(cat.Limits); err != nil || !base.UnknownServer.valid() || !base.Pins.NewTool.valid() || !base.Pins.ChangedTool.valid() || base.Trust.resolved() != nil {
		return nil, errors.New("mcp defaults are incomplete")
	}
	for _, l := range layers {
		if len(l.Data) > cat.Limits.MaxFileBytes {
			return nil, fmt.Errorf("mcp policy %s: larger than %d bytes", l.Name, cat.Limits.MaxFileBytes)
		}
		var over Settings
		if err := decodeStrict(l.Data, &over); err != nil {
			return nil, fmt.Errorf("mcp policy %s: %w", l.Name, err)
		}
		if err := over.validate(cat.Limits); err != nil {
			return nil, fmt.Errorf("mcp policy %s: %w", l.Name, err)
		}
		base = merge(base, over, l.Tighten)
		if err := base.Trust.resolved(); err != nil {
			return nil, fmt.Errorf("mcp policy %s: %w", l.Name, err)
		}
	}
	return &Policy{s: base, cat: cat}, nil
}

// Trust returns the merged trust settings.
func (p *Policy) Trust() TrustSettings { return p.s.Trust }

// Catalog returns the embedded data the policy was built with.
func (p *Policy) Catalog() *Catalog { return p.cat }

// PinVerdicts returns the verdicts for a new and a changed tool.
func (p *Policy) PinVerdicts() (newTool, changed Verdict) {
	return p.s.Pins.NewTool, p.s.Pins.ChangedTool
}

// Result is the answer for one MCP tool name.
type Result struct {
	Verdict Verdict
	// Rule is one of the Rule constants.
	Rule   string
	Server string
	Tool   string
	Class  Class
	// Name and Why are the id and reason of the matching policy rule, if any.
	// They are text of the policy file.
	Name, Why string
}

// Decide judges a tool name of the form mcp__server__tool. The strictest of
// the matching rules wins, whatever their order. Without a matching rule the
// default of the server (or of unknown servers) applies, and a class floor
// keeps it from covering a tool that looks dangerous.
func (p *Policy) Decide(name string) Result {
	server, tool, ok := splitTool(name)
	res := Result{Server: server, Tool: tool, Class: ClassUnknown}
	if ok {
		res.Class = p.cat.Classify(tool)
	}
	matched := false
	for _, r := range p.s.Rules {
		if !glob(r.Match, name) {
			continue
		}
		if !matched || r.Verdict.rank() > res.Verdict.rank() {
			res.Verdict, res.Name, res.Why = r.Verdict, r.ID, r.Reason
		}
		matched = true
	}
	if matched {
		res.Rule = RuleRule
		return res
	}
	base, rule := p.s.UnknownServer, RuleUnknownServer
	if sv, listed := p.s.Servers[server]; listed {
		rule = RuleServerDefault
		if sv.Default != "" {
			base = sv.Default
		}
	}
	res.Verdict = Stricter(base, p.cat.Floors[string(res.Class)])
	if res.Verdict == Allow {
		res.Rule = ""
		return res
	}
	res.Rule = rule
	return res
}

// ResultTier is the trust tier of the output of a tool of this server:
// "semi" when the user or the administrator said so, "untrusted" otherwise.
func (p *Policy) ResultTier(name string) string {
	server, _, ok := splitTool(name)
	if ok && p.s.Servers[server].ResultTier == TierSemi {
		return TierSemi
	}
	return TierUntrusted
}

// Known reports whether the policy lists the server of the tool name.
func (p *Policy) Known(name string) bool {
	server, _, ok := splitTool(name)
	if !ok {
		return false
	}
	_, listed := p.s.Servers[server]
	return listed
}
