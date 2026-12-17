package uiapp

import (
	"time"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/presence"
)

// EffectivePresence is the presence configuration with what the managed file
// sets on top, read the way the guard commands read it. Only the managed file
// may change the proof. A configuration that cannot be read keeps the strict
// defaults and switches the grace window off, because the unreadable managed
// file may have done that.
func EffectivePresence(base presence.Config, res config.Resolved, rerr error) presence.Config {
	if rerr != nil {
		base.Grace.Default = 0
		return base
	}
	p := res.Config.Presence
	managedGrace := time.Duration(-1)
	if d, err := time.ParseDuration(p.Grace); p.Grace != "" && err == nil {
		managedGrace = d
	}
	base.Grace.Default = base.Grace.Window(managedGrace)
	if p.Required != nil && !*p.Required {
		base.Required = false
	}
	if p.TerminalStrength != "" {
		base.MinStrength.Terminal = presence.Strength(p.TerminalStrength)
	}
	if p.UIStrength != "" {
		base.MinStrength.UI = presence.Strength(p.UIStrength)
	}
	return base
}
