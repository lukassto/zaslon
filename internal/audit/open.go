package audit

import (
	"path/filepath"

	"github.com/lukassto/zaslon/internal/taint"
)

// Open prepares the log at path with the embedded defaults and the real
// machine behind it. Use [New] to inject a configuration or fakes.
func Open(path string) (*Log, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return nil, err
	}
	return New(path, cfg, SystemDeps(cfg))
}

// DefaultPath returns the log location with the embedded defaults, see
// [Config.LogPath]. getenv looks up an environment variable, "" for unset.
func DefaultPath(getenv func(string) string) (string, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return "", err
	}
	return cfg.LogPath(getenv)
}

// LogPath returns the log location: the file named by the override variable,
// else the default file name in the taint state directory, so one directory
// holds everything the guard remembers.
func (c Config) LogPath(getenv func(string) string) (string, error) {
	if p := getenv(c.Env.FileVar); p != "" {
		return p, nil
	}
	dir, err := taint.DefaultDir(getenv)
	if err != nil {
		return "", wrap("create_dir", err)
	}
	return filepath.Join(dir, c.Files.DefaultName), nil
}
