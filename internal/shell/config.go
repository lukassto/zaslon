package shell

import (
	"fmt"
	"io/fs"

	"github.com/lukassto/zaslon/internal/longopts"
)

// config is everything the analysis reads but never changes: the effective
// limits, the catalogue of notes and the compiled tables. It is built once by
// New and shared by every Analyze call, so it needs no locking.
type config struct {
	limits   Limits
	notes    notes
	wrappers map[string]wrapperSpec
	interps  *interpreters
	cmds     *commands
	win      *winTables
	// abbrev expands abbreviated long options of the option_exec table.
	abbrev *longopts.Resolver
}

// loadConfig reads all data files from fsys, applies the limit overrides and
// validates everything. Nothing is returned for a half-valid data set.
func loadConfig(fsys fs.FS, over Limits, overlay []byte) (*config, error) {
	defaults, err := decodeStrict[Limits](fsys, fileLimits)
	if err != nil {
		return nil, err
	}
	lim, err := resolveLimits(defaults, over)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fileLimits, err)
	}
	cfg := &config{limits: lim, abbrev: longopts.NewDefault()}
	if cfg.notes, err = loadNotes(fsys, lim); err != nil {
		return nil, err
	}
	if cfg.wrappers, err = loadWrappers(fsys, cfg.notes); err != nil {
		return nil, err
	}
	if err = addOverlay(cfg.wrappers, overlay, cfg.notes, lim.MaxInput); err != nil {
		return nil, err
	}
	if cfg.interps, err = loadInterpreters(fsys); err != nil {
		return nil, err
	}
	if cfg.cmds, err = loadCommands(fsys); err != nil {
		return nil, err
	}
	if cfg.win, err = loadWindows(fsys); err != nil {
		return nil, err
	}
	return cfg, nil
}
