package banner

import (
	"bytes"
	_ "embed" // banner.yaml is part of the binary, so the logo can never be missing.
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"
)

//go:embed data/banner.yaml
var bannerYAML []byte

// DefaultConfig returns the embedded, validated banner data.
func DefaultConfig() (Config, error) { return ParseConfig(bannerYAML) }

// ParseConfig decodes YAML with unknown keys rejected and validates the result.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("%w", fail("syntax", "detail", err.Error()))
	}
	if _, err := compile(c); err != nil {
		return Config{}, err
	}
	return c, nil
}
