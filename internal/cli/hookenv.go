package cli

import (
	"path/filepath"
	"strings"

	"github.com/lukassto/zaslon/internal/config"
)

// resolveHook loads the configuration of a hook process. It reads the config
// file at its default place and the managed file, and applies no ZASLON_*
// variable and not ZASLON_CONFIG. The managed file is the one layer a repo or
// the agent cannot write, so it is the place for settings that must hold. The host copies the env block of any settings file, also the
// one of a repository, into the environment of the hook, and the hook cannot
// tell such a value from one the person set. Env overrides could switch off
// the audit log, select the off preset or point the hook at another state
// directory or config file, so the hook does not read them at all. Commands a
// person runs keep the overrides, see [shared.resolve].
//
// ZASLON_HOME is the one exception: it moves the whole directory of Zaslon
// files, it is validated (see [zhome.Validate]) before it gets here, and the
// hook takes it from the process environment only. A set value that is
// invalid makes the hook answer ask for every call.
func (s shared) resolveHook(flags map[string]string) (config.Resolved, error) {
	if err := s.homeError(); err != nil {
		return config.Resolved{}, err
	}
	if names := s.ignoredHookEnv(); len(names) > 0 {
		s.printf(s.Err, "cli.hook.env_ignored", "names", strings.Join(names, ", "))
	}
	path := filepath.Join(s.configRoot(), configFileName)
	return config.Resolve(config.Sources{FS: s.FS, Path: path, ManagedPath: s.Platform.ManagedConfig, Flags: flags})
}

// ignoredHookEnv lists the Zaslon variables of the environment that the hook
// does not apply, in a stable order, so the hook can say so on stderr.
func (s shared) ignoredHookEnv() []string {
	var names []string
	for _, k := range config.Keys() {
		if s.Getenv(k.Env) != "" {
			names = append(names, k.Env)
		}
	}
	if s.Getenv(envConfigFile) != "" {
		names = append(names, envConfigFile)
	}
	return names
}
