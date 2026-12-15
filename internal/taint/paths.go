package taint

import (
	"path/filepath"
	"runtime"
)

// DefaultDir returns the directory for state files using the embedded paths.
// getenv looks up an environment variable, "" for unset.
func DefaultDir(getenv func(string) string) (string, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return "", err
	}
	return cfg.StateDir(getenv, runtime.GOOS)
}

// DefaultDirUnder is DefaultDir for a process that has a validated ZASLON_HOME:
// the override variable still wins, then homeState, the state folder below the
// home. An empty homeState means the platform default.
func DefaultDirUnder(getenv func(string) string, homeState string) (string, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return "", err
	}
	if d := getenv(cfg.Paths.OverrideEnv); d != "" || homeState == "" {
		return cfg.StateDir(getenv, runtime.GOOS)
	}
	return homeState, nil
}

// StateDir resolves the state directory for goos. The override variable wins
// when set. Otherwise an absolute XDG variable is used as <xdg>/<xdg_dir>.
// Without it: a directory below the home directory (the one macOS documents
// for per-user application state on darwin) or the Windows local data
// variable. The state is machine local on purpose, so it is not placed in a
// roaming location. The home directory comes from the home variable, like
// os.UserHomeDir, so everything stays injectable.
func (c Config) StateDir(getenv func(string) string, goos string) (string, error) {
	p := c.Paths
	if d := getenv(p.OverrideEnv); d != "" {
		return d, nil
	}
	if d := getenv(p.XDGEnv); filepath.IsAbs(d) {
		return filepath.Join(d, p.XDGDir), nil
	}
	if goos == "windows" {
		if d := getenv(p.WindowsEnv); filepath.IsAbs(d) {
			return filepath.Join(append([]string{d}, p.WindowsDir...)...), nil
		}
	}
	home := getenv(p.HomeEnv)
	if goos == "windows" {
		home = getenv(p.HomeEnvWindows)
	}
	if home == "" {
		return "", fail("no_home")
	}
	if goos == "darwin" {
		return filepath.Join(append([]string{home}, p.DarwinDir...)...), nil
	}
	return filepath.Join(append([]string{home}, p.DefaultDir...)...), nil
}
