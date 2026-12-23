package grant

import (
	"slices"
	"time"
)

// Match finds the active grant that lets a write to a path pass the rule. The
// rule must be on the list of the configuration now and on the grant, so
// narrowing the list ends the relaxation of grants made before.
func (c Config) Match(list []Grant, rule string, forms []string, fold bool, now time.Time) (Grant, bool) {
	r, ok := c.RuleByID(rule)
	if !ok {
		return Grant{}, false
	}
	for _, g := range list {
		if !g.IsCommand() && g.Active(now) && slices.Contains(g.Rules, rule) && g.Covers(forms, r.OnlyPaths, fold) {
			return g, true
		}
	}
	return Grant{}, false
}
