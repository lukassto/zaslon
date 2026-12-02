package cli

import (
	"errors"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/canary"
	"github.com/lukassto/zaslon/internal/config"
)

// canaryDirName is the folder of the decoy registry inside the state
// directory. The taint state lives in the state directory itself, so a
// subfolder keeps the two apart.
const canaryDirName = "canary"

// errCanaryUnavailable means this binary was built without a decoy registry.
var errCanaryUnavailable = errors.New("no decoy registry is built into this binary")

// canaryStore opens the decoy registry below the state directory.
func (s shared) canaryStore(c config.Config) (*canary.Store, error) {
	if s.Canary.FS == nil {
		return nil, errCanaryUnavailable
	}
	dir, err := s.stateDir(c)
	if err != nil {
		return nil, err
	}
	cfg, err := canary.DefaultConfig()
	if err != nil {
		return nil, err
	}
	formats, err := canary.DefaultFormats(cfg)
	if err != nil {
		return nil, err
	}
	return canary.NewStore(filepath.Join(dir, canaryDirName), s.Canary, cfg, formats)
}

// openCanary returns the registry of one hook call, or nil when this binary
// has none. The registry is read on first use, so a call that never asks
// costs nothing, and a registry that cannot be opened answers as unreadable,
// which makes the policy ask.
func (s shared) openCanary(c config.Config) *app.Canary {
	if s.Canary.FS == nil {
		return nil
	}
	cfg, _ := canary.DefaultConfig() // an embedded file, the store reports a damaged one
	return app.NewCanary(func() (app.CanarySnapshot, error) {
		store, err := s.canaryStore(c)
		if err != nil {
			return nil, err
		}
		return app.StoreLoader(store)()
	}, cfg.Hash)
}
