package app

import (
	_ "embed" // monitor.yml is part of the binary, so a missing file cannot mean "nothing is protected".
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/policy"
)

//go:embed data/monitor.yml
var monitorYAML []byte

// Monitor decides which verdicts are observed only. The zero value enforces
// everything.
type Monitor struct {
	// All observes every rule except the guarded and pinned ones.
	All bool
	// Rules are rule ids, or packs written as "git.*", observed whatever All says.
	Rules []string

	guarded, pinned []string
}

type monitorData struct {
	Guarded []string `yaml:"guarded"`
	Pinned  []string `yaml:"pinned"`
}

// NewMonitor builds a Monitor with the embedded protection lists.
func NewMonitor(all bool, rules []string) (Monitor, error) {
	var d monitorData
	if err := yaml.Unmarshal(monitorYAML, &d); err != nil {
		return Monitor{}, fmt.Errorf("monitor data: %w", err)
	}
	if len(d.Guarded) == 0 || len(d.Pinned) == 0 {
		return Monitor{}, errors.New("monitor data: guarded and pinned must not be empty")
	}
	return Monitor{All: all, Rules: rules, guarded: d.Guarded, pinned: d.Pinned}, nil
}

// Active reports whether any verdict can be observed only.
func (m Monitor) Active() bool { return m.All || len(m.Rules) > 0 }

// Observes reports whether the decision is observed only: it must be a
// verdict that would interrupt the call and its rule must be covered.
func (m Monitor) Observes(d policy.Decision) bool {
	if d.Verdict != policy.Ask && d.Verdict != policy.Deny {
		return false
	}
	return m.covers(d.RuleID)
}

// covers applies the protection lists in the order of their strength: a
// pinned id is never covered, a guarded id only by its exact id.
func (m Monitor) covers(id string) bool {
	if hasAnyPrefix(id, m.pinned) {
		return false
	}
	if m.listed(id, true) {
		return true
	}
	if hasAnyPrefix(id, m.guarded) {
		return false
	}
	return m.All || m.listed(id, false)
}

// listed checks the rule list. With exact set, a pack pattern is ignored.
func (m Monitor) listed(id string, exact bool) bool {
	for _, r := range m.Rules {
		switch {
		case r == id:
			return true
		case !exact && strings.HasSuffix(r, ".*") && strings.HasPrefix(id, strings.TrimSuffix(r, "*")):
			return true
		}
	}
	return false
}

func hasAnyPrefix(id string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(id, p) {
			return true
		}
	}
	return false
}
