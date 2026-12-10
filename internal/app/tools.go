package app

import (
	"bytes"
	_ "embed" // tools.yml is part of the binary, so a missing file can never mean "every tool is known".
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"
)

//go:embed tools.yml
var toolsYAML []byte

// toolCatalog says which tool names the guard recognises.
type toolCatalog struct {
	// Shell are the tools whose "command" input is a shell line.
	Shell    []string `yaml:"shell_tools"`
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
	if len(c.Tools) == 0 || len(c.Shell) == 0 {
		return toolCatalog{}, errors.New("app tools: known_tools and shell_tools must not be empty")
	}
	return c, nil
}

// shell reports whether the tool runs its "command" input as a shell line.
func (c toolCatalog) shell(name string) bool { return slices.Contains(c.Shell, name) }

// known reports whether the name is a listed tool or has a listed prefix. The
// match is exact and case sensitive, like the host's own.
func (c toolCatalog) known(name string) bool {
	if slices.Contains(c.Tools, name) || c.shell(name) {
		return true
	}
	for _, p := range c.Prefixes {
		if p != "" && strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// embeddedCatalog is the catalog of the embedded tools.yml. BuildCall and the
// post hook have no evaluator at hand, and a file that is part of the binary
// is parsed once.
var embeddedCatalog = sync.OnceValues(func() (toolCatalog, error) { return loadToolCatalog(toolsYAML) })

// isShellTool reports whether the tool's input is a shell line. When the
// embedded catalog does not load (New refuses to start then), every tool counts
// as a shell tool, so a command is analysed rather than skipped.
func isShellTool(name string) bool {
	c, err := embeddedCatalog()
	return err != nil || c.shell(name)
}

// commandOf returns the shell line of a shell tool call and whether it is a
// usable one: a non empty string. A call without one has nothing the guard can
// judge, so it asks (see Evaluator.judge).
func commandOf(input map[string]any) (string, bool) {
	s, ok := input["command"].(string)
	return s, ok && strings.TrimSpace(s) != ""
}
