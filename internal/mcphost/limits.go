package mcphost

import (
	"bytes"
	_ "embed" // the limits are part of the binary, so they can never be missing.
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"
)

//go:embed data/limits.yml
var limitsYAML []byte

// Limits bound what the readers accept.
type Limits struct {
	MaxConfigBytes int `yaml:"max_config_bytes"`
	MaxServers     int `yaml:"max_servers"`
	MaxArgs        int `yaml:"max_args"`
	MaxEnv         int `yaml:"max_env"`
	MaxHeaders     int `yaml:"max_headers"`
	MaxString      int `yaml:"max_string"`
	MinKeyBytes    int `yaml:"min_key_bytes"`
	// MaxCacheFiles and MaxCacheBytes bound the identity cache of the app layer.
	MaxCacheFiles int `yaml:"max_cache_files"`
	MaxCacheBytes int `yaml:"max_cache_bytes"`
}

// SourceLimits decodes the embedded YAML. The generator reads its input
// through it and a test proves the generated limits equal it.
func SourceLimits() (Limits, error) {
	var l Limits
	dec := yaml.NewDecoder(bytes.NewReader(limitsYAML))
	dec.KnownFields(true)
	if err := dec.Decode(&l); err != nil && !errors.Is(err, io.EOF) {
		return l, fmt.Errorf("mcphost limits: %w", err)
	}
	return l, nil
}

// DefaultLimits returns the embedded limits. The hook runs on the Go table
// generated from the YAML, so it parses no YAML.
func DefaultLimits() (Limits, error) {
	l := generatedLimits()
	if l == nil {
		src, err := SourceLimits()
		if err != nil {
			return src, err
		}
		l = &src
	}
	return *l, l.Validate()
}

// Validate rejects limits that would make the readers unbounded or useless.
func (l Limits) Validate() error {
	for name, v := range map[string]int{
		"max_config_bytes": l.MaxConfigBytes, "max_servers": l.MaxServers, "max_args": l.MaxArgs,
		"max_env": l.MaxEnv, "max_headers": l.MaxHeaders, "max_string": l.MaxString,
		"min_key_bytes": l.MinKeyBytes, "max_cache_files": l.MaxCacheFiles, "max_cache_bytes": l.MaxCacheBytes,
	} {
		if v < 1 {
			return fmt.Errorf("mcphost limits: %s must be positive", name)
		}
	}
	return nil
}
