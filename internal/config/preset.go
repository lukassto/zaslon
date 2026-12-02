package config

import (
	"embed"
	"errors"
	"fmt"
)

//go:embed presets/*.yml
var presetFS embed.FS

// PresetOverlay returns the policy engine overlay of a preset. The overlay is
// data in presets/<name>.yml, applied over the engine defaults, so changing
// what a preset means never touches code.
func PresetOverlay(name string) ([]byte, error) {
	if name == "" {
		return nil, errors.New("config: empty preset name")
	}
	data, err := presetFS.ReadFile("presets/" + name + ".yml")
	if err != nil {
		return nil, fmt.Errorf("config: unknown preset %q: %w", name, err)
	}
	return data, nil
}
