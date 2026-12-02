package audit

import (
	"bytes"
	_ "embed" // audit.yaml is part of the binary, so the limits can never be missing.
	"errors"
	"io"

	"go.yaml.in/yaml/v3"
)

//go:embed data/audit.yaml
var auditYAML []byte

// DefaultConfig returns the embedded, validated configuration.
func DefaultConfig() (Config, error) { return ParseConfig(auditYAML) }

// ParseConfig decodes YAML with unknown keys rejected and validates the result.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fail("cfg_syntax", "detail", err.Error())
	}
	return c, c.Validate()
}
