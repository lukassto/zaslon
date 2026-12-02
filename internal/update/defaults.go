package update

import (
	"bytes"
	_ "embed" // defaults.yml is part of the binary, so a missing file can never mean "no defaults".
	"fmt"

	"go.yaml.in/yaml/v3"
)

//go:embed defaults.yml
var defaultsYAML []byte

// DefaultConfig returns the embedded defaults. An error means the binary was
// built with a broken defaults.yml, which a test prevents.
func DefaultConfig() (Config, error) {
	return ParseConfig(defaultsYAML)
}

// ParseConfig decodes and validates a config document. Unknown keys are an
// error, so a typo in a key can never silently fall back to a default.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("update config: %w", err)
	}
	if err := c.Validate(); err != nil {
		return Config{}, fmt.Errorf("update config: %w", err)
	}
	return c, nil
}
