package update

import "strings"

// refuseInAgentSession fails when one of the configured environment variables
// is set. An agent must never replace the guard that watches it, and the check
// uses the injected lookup, not the process environment.
func refuseInAgentSession(cfg Config, env func(string) string) error {
	if env == nil {
		return nil
	}
	for _, name := range cfg.RefuseEnv {
		if strings.TrimSpace(env(name)) != "" {
			return newErr(ErrAgentSession, "error.agent_session", "name", name)
		}
	}
	return nil
}
