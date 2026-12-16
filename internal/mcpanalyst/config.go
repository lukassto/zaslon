package mcpanalyst

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"

	"go.yaml.in/yaml/v3"
)

//go:embed data/mcpanalyst.yaml
var configYAML []byte

// Tool is the text of one tool.
type Tool struct {
	Description string `yaml:"description"`
}

// Config is data/mcpanalyst.yaml.
type Config struct {
	Version          int      `yaml:"version"`
	ServerName       string   `yaml:"server_name"`
	ProtocolVersions []string `yaml:"protocol_versions"`
	Limits           struct {
		MaxMessageBytes int `yaml:"max_message_bytes"`
		MaxResultBytes  int `yaml:"max_result_bytes"`
		MaxDraftBytes   int `yaml:"max_draft_bytes"`
		MaxTryCommands  int `yaml:"max_try_commands"`
		MaxCommandBytes int `yaml:"max_command_bytes"`
	} `yaml:"limits"`
	Instructions string          `yaml:"instructions"`
	Tools        map[string]Tool `yaml:"tools"`
}

// DefaultConfig decodes the embedded configuration.
func DefaultConfig() (Config, error) { return ParseConfig(configYAML) }

// ParseConfig decodes strictly and validates.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("mcpanalyst: decode config: %w", err)
	}
	return c, c.Validate()
}

func (c Config) limitsBad() bool {
	l := c.Limits
	return l.MaxMessageBytes < 1024 || l.MaxResultBytes < 1024 || l.MaxDraftBytes < 1 || l.MaxTryCommands < 0 || l.MaxCommandBytes < 1
}

// Validate rejects a configuration that cannot work.
func (c Config) Validate() error {
	switch {
	case c.Version != 1 || c.ServerName == "" || len(c.ProtocolVersions) == 0:
		return errors.New("mcpanalyst: identity or protocol versions are missing")
	case c.limitsBad():
		return errors.New("mcpanalyst: limits are inconsistent")
	}
	for _, name := range toolNames() {
		if c.Tools[name].Description == "" {
			return fmt.Errorf("mcpanalyst: tool %s has no description", name)
		}
	}
	return nil
}
