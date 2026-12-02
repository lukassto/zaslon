package cli

import (
	"context"
	"strings"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
)

// monitorChecks returns the doctor check for monitor mode, but only when some
// monitor setting is active: a person who never used it sees no new line. The
// check never reports ok, because a guard that only observes is not guarding.
func (c doctorCmd) monitorChecks(res config.Resolved) []doctor.Check {
	judge, err := c.engine(res.Config, false)
	if err != nil {
		return nil // the policy check reports the broken engine
	}
	mon, err := monitorFor(res, judge)
	if err != nil || !mon.Active() {
		return nil
	}
	return []doctor.Check{c.check(idMonitor, func(context.Context) doctor.Result {
		if mon.All {
			return c.result(doctor.Warn, "zaslon.monitor.all", "rules", itoa(len(mon.Rules)))
		}
		return c.result(doctor.Warn, "zaslon.monitor.rules", "rules", strings.Join(mon.Rules, ", "))
	})}
}

// Values of the config key "mode".
const (
	modeEnforce = "enforce"
	modeMonitor = "monitor"
)

// monitorSource is implemented by a judge that knows the monitor lists of the
// policy files it applied. The policy engine does, test fakes need not.
type monitorSource interface{ MonitorRules() []string }

// monitorFor builds the monitor of a process from the config and the policy
// files. When the managed file sets lock: true, only the monitor settings that
// the managed file itself made count: the mode and rule list of config.yml and
// the monitor lists of the policy files are ignored, so a person or a project
// cannot observe a rule an administrator enforces.
func monitorFor(res config.Resolved, judge app.Judge) (app.Monitor, error) {
	cfg := res.Config
	if res.Locked() {
		all := cfg.Mode == modeMonitor && res.Origins["mode"] == config.OriginManaged
		var rules []string
		if res.Origins["monitor_rules"] == config.OriginManaged {
			rules = append(rules, cfg.MonitorRules...)
		}
		return app.NewMonitor(all, rules)
	}
	rules := append([]string(nil), cfg.MonitorRules...)
	if src, ok := judge.(monitorSource); ok {
		rules = append(rules, src.MonitorRules()...)
	}
	return app.NewMonitor(cfg.Mode == modeMonitor, rules)
}
