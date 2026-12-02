package app

import (
	"bytes"
	_ "embed" // tools.yml is part of the binary, so a missing file can never mean "every tool is known".
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed tools.yml
var toolsYAML []byte

// toolCatalog says which tool names the guard recognises.
type toolCatalog struct {
	Tools    []string `yaml:"known_tools"`
	Prefixes []string `yaml:"known_prefixes"`
}

func loadToolCatalog(data []byte) (toolCatalog, error) {
	var c toolCatalog
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return toolCatalog{}, fmt.Errorf("app tools: %w", err)
	}
	if len(c.Tools) == 0 {
		return toolCatalog{}, errors.New("app tools: known_tools is empty")
	}
	return c, nil
}

// known reports whether the name is a listed tool or has a listed prefix. The
// match is exact and case sensitive, like the host's own.
func (c toolCatalog) known(name string) bool {
	if slices.Contains(c.Tools, name) {
		return true
	}
	for _, p := range c.Prefixes {
		if p != "" && strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}
