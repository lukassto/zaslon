package doctor

import (
	"strings"

	"github.com/lukassto/zaslon/internal/settings"
)

// guardEnv checks the env block of every settings layer (user, project,
// local, managed). The host copies that block into the environment of the
// hook, so a repository could use it to weaken the guard. A Zaslon variable
// fails the check: the hook ignores it by design, and the finding tells the
// person that somebody tried, or that a setup relies on something that does
// not work. A variable that moves the home, state or temporary directories or
// loads code (HOME, XDG_*, PATH, LD_PRELOAD, GIT_*) only warns, because the
// hook cannot tell it from a legitimate one and other tools may need it.
func (h *hostChecks) guardEnv() Result {
	h.load()
	guarded := h.envFindings(func(name string) bool {
		return strings.HasPrefix(strings.ToUpper(name), strings.ToUpper(h.cfg.Host.GuardedEnvPrefix))
	})
	risky := h.envFindings(h.risky)
	homeSet := h.envFindings(func(name string) bool { return strings.EqualFold(name, h.cfg.Host.HomeEnv) })
	switch {
	case len(homeSet) > 0:
		return Result{
			Status: Fail,
			Detail: h.text("env.home.detail", "where", strings.Join(homeSet, "; "), "name", h.cfg.Host.HomeEnv),
			Fix:    h.text("env.home.fix", "name", h.cfg.Host.HomeEnv),
		}
	case len(guarded) > 0:
		return Result{
			Status: Fail,
			Detail: h.text("env.fail.detail", "where", strings.Join(guarded, "; ")),
			Fix:    h.text("env.fail.fix"),
		}
	case len(risky) > 0:
		return Result{
			Status: Warn,
			Detail: h.text("env.risky.detail", "where", strings.Join(risky, "; ")),
			Fix:    h.text("env.risky.fix"),
		}
	}
	return Result{Status: OK, Detail: h.text("env.ok.detail")}
}

// risky reports whether an env name can redirect the hook.
func (h *hostChecks) risky(name string) bool {
	up := strings.ToUpper(name)
	for _, n := range h.cfg.Host.RiskyEnvNames {
		if up == strings.ToUpper(n) {
			return true
		}
	}
	for _, p := range h.cfg.Host.RiskyEnvPrefixes {
		if strings.HasPrefix(up, strings.ToUpper(p)) {
			return true
		}
	}
	return false
}

// envFindings lists, per settings source, the env names that match.
func (h *hostChecks) envFindings(match func(string) bool) []string {
	var found []string
	for _, s := range h.sources {
		names := settings.EnvKeysMatching(s.Data, match)
		if len(names) == 0 {
			continue
		}
		found = append(found, h.text("env.where", "scope", string(s.Scope), "path", s.Path, "names", strings.Join(names, ", ")))
	}
	return found
}
