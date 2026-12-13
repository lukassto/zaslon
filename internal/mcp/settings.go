package mcp

import (
	"errors"
	"fmt"
	"time"
)

// Verdict is allow, ask or deny.
type Verdict string

// Verdicts, strictest last.
const (
	Allow Verdict = "allow"
	Ask   Verdict = "ask"
	Deny  Verdict = "deny"
)

func (v Verdict) valid() bool { return v == Allow || v == Ask || v == Deny }

func (v Verdict) rank() int {
	switch v {
	case Deny:
		return 3
	case Ask:
		return 2
	case Allow:
		return 1
	}
	return 0
}

// Stricter returns the stricter of two verdicts. An invalid verdict loses to
// a valid one and two invalid ones give ask.
func Stricter(a, b Verdict) Verdict {
	switch {
	case !a.valid() && !b.valid():
		return Ask
	case a.rank() >= b.rank():
		return a
	}
	return b
}

// Settings is one layer of the MCP policy: the file mcp.yml of the user, the
// project or the administrator, or the embedded defaults. A field left out
// keeps the value of the layer below.
type Settings struct {
	Version int `yaml:"version"`
	// UnknownServer is the default verdict for tools of servers not in Servers.
	UnknownServer Verdict `yaml:"unknown_server"`
	// Servers are the servers the policy knows, by the name in mcp__name__tool.
	Servers map[string]Server `yaml:"servers"`
	// Rules match whole tool names by glob. The strictest matching rule wins.
	Rules []Rule `yaml:"rules"`
	Pins  Pins   `yaml:"pins"`
	// Trust is how long and how far a person's trust in a server reaches.
	Trust TrustSettings `yaml:"trust"`
}

// Server is the policy of one server.
type Server struct {
	// Default is the verdict for its tools that no rule matches, capped by the
	// class floors. Empty means the unknown server verdict.
	Default Verdict `yaml:"default"`
	// ResultTier is the trust tier of what its tools return: "untrusted"
	// (the default) or "semi". Only the user and managed layers can set it.
	ResultTier string `yaml:"result_tier"`
}

// Rule is one explicit verdict for the tool names that match.
type Rule struct {
	ID      string  `yaml:"id"`
	Match   string  `yaml:"match"`
	Verdict Verdict `yaml:"verdict"`
	Reason  string  `yaml:"reason"`
}

// Pins are the verdicts for a tool that a pinned server shows for the first
// time or with an input field it has not shown before.
type Pins struct {
	NewTool     Verdict `yaml:"new_tool"`
	ChangedTool Verdict `yaml:"changed_tool"`
}

// TrustSettings are the keys of the trust: block of mcp.yml. A zero value
// keeps the value of the layer below.
type TrustSettings struct {
	// Enabled switches the use of trust records off with false. The hook then
	// treats every server as one nobody trusted.
	Enabled *bool `yaml:"enabled"`
	// DefaultExpiry is how long `zaslon mcp trust` trusts a server when no
	// expiry is given. MaxExpiry is the longest a person can ask for.
	DefaultExpiry time.Duration `yaml:"default_expiry"`
	MaxExpiry     time.Duration `yaml:"max_expiry"`
	// MaxConfigBytes is the largest host config file that is read for an
	// identity. A larger file has none.
	MaxConfigBytes int `yaml:"max_config_bytes"`
}

func (t TrustSettings) validate() error {
	if t.DefaultExpiry < 0 || t.MaxExpiry < 0 || t.MaxConfigBytes < 0 {
		return errors.New("trust: values must not be negative")
	}
	return nil
}

// Resolved checks a merged value: every key is set and the default fits under
// the maximum.
func (t TrustSettings) resolved() error {
	if t.Enabled == nil || t.DefaultExpiry <= 0 || t.MaxExpiry <= 0 || t.MaxConfigBytes <= 0 {
		return errors.New("trust settings are incomplete")
	}
	if t.DefaultExpiry > t.MaxExpiry {
		return errors.New("trust: default_expiry is longer than max_expiry")
	}
	return nil
}

// On reports whether trust records are used.
func (t TrustSettings) On() bool { return t.Enabled != nil && *t.Enabled }

// Tier names of Server.ResultTier.
const (
	TierUntrusted = "untrusted"
	TierSemi      = "semi"
)

func (s Settings) validate(l Limits) error {
	if err := s.validateTop(l); err != nil {
		return err
	}
	for name, sv := range s.Servers {
		if err := sv.validate(name); err != nil {
			return err
		}
	}
	for i, r := range s.Rules {
		if r.Match == "" || !r.Verdict.valid() {
			return fmt.Errorf("rule %d needs a match and a verdict of allow, ask or deny", i+1)
		}
	}
	if err := s.Trust.validate(); err != nil {
		return err
	}
	return s.Pins.validate()
}

func (s Settings) validateTop(l Limits) error {
	if s.Version != 0 && s.Version != 1 {
		return fmt.Errorf("version %d is not supported", s.Version)
	}
	if s.UnknownServer != "" && !s.UnknownServer.valid() {
		return fmt.Errorf("unknown_server %q is not allow, ask or deny", s.UnknownServer)
	}
	if len(s.Servers) > l.MaxServers || len(s.Rules) > l.MaxRules {
		return errors.New("too many servers or rules")
	}
	return nil
}

func (p Pins) validate() error {
	for _, v := range []Verdict{p.NewTool, p.ChangedTool} {
		if v != "" && !v.valid() {
			return fmt.Errorf("pins: %q is not allow, ask or deny", v)
		}
	}
	return nil
}

func (sv Server) validate(name string) error {
	if name == "" {
		return errors.New("a server has an empty name")
	}
	if sv.Default != "" && !sv.Default.valid() {
		return fmt.Errorf("server %s: default %q is not allow, ask or deny", name, sv.Default)
	}
	if t := sv.ResultTier; t != "" && t != TierUntrusted && t != TierSemi {
		return fmt.Errorf("server %s: result_tier %q is not untrusted or semi", name, t)
	}
	return nil
}

// merge applies over on top of base. With tighten set the layer can only make
// things stricter: its allow rules, lenient defaults and tiers are dropped.
func merge(base, over Settings, tighten bool) Settings {
	out := base
	out.Servers = make(map[string]Server, len(base.Servers)+len(over.Servers))
	for k, v := range base.Servers {
		out.Servers[k] = v
	}
	out.Rules = append([]Rule(nil), base.Rules...)
	out.UnknownServer = pick(base.UnknownServer, over.UnknownServer, tighten)
	out.Pins.NewTool = pick(base.Pins.NewTool, over.Pins.NewTool, tighten)
	out.Pins.ChangedTool = pick(base.Pins.ChangedTool, over.Pins.ChangedTool, tighten)
	out.Trust = mergeTrust(base.Trust, over.Trust, tighten)
	for name, sv := range over.Servers {
		cur := out.Servers[name]
		if sv.Default != "" {
			cur.Default = pick(cur.Default, sv.Default, tighten)
		}
		if sv.ResultTier != "" && !tighten {
			cur.ResultTier = sv.ResultTier
		}
		out.Servers[name] = cur
	}
	for _, r := range over.Rules {
		if tighten && r.Verdict == Allow {
			continue
		}
		out.Rules = append(out.Rules, r)
	}
	return out
}

// pick returns over, or the stricter of both when tighten is set. An empty
// over keeps base.
func pick(base, over Verdict, tighten bool) Verdict {
	switch {
	case over == "":
		return base
	case tighten && base != "":
		return Stricter(base, over)
	case tighten && over == Allow:
		return base // a layer that can only tighten cannot start with a lenient value
	}
	return over
}

// mergeTrust applies the trust block of a layer. A layer that can only tighten
// can switch trust off and shorten what it allows, and nothing else, so a
// repository file never grants more trust than the user did.
func mergeTrust(base, over TrustSettings, tighten bool) TrustSettings {
	out := base
	if over.Enabled != nil && (!tighten || !*over.Enabled) {
		out.Enabled = over.Enabled
	}
	out.DefaultExpiry = pickNumber(base.DefaultExpiry, over.DefaultExpiry, tighten)
	out.MaxExpiry = pickNumber(base.MaxExpiry, over.MaxExpiry, tighten)
	out.MaxConfigBytes = pickNumber(base.MaxConfigBytes, over.MaxConfigBytes, tighten)
	if tighten && out.DefaultExpiry > out.MaxExpiry && out.MaxExpiry > 0 {
		out.DefaultExpiry = out.MaxExpiry
	}
	return out
}

// pickNumber returns over when set, or the smaller of both when tighten is set.
func pickNumber[T ~int | ~int64](base, over T, tighten bool) T {
	switch {
	case over == 0:
		return base
	case tighten && base != 0 && over > base:
		return base
	}
	return over
}
