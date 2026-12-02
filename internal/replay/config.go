package replay

import (
	_ "embed" // replay.yml is part of the binary.
	"errors"
	"fmt"
	"regexp"

	"go.yaml.in/yaml/v3"
)

//go:embed data/replay.yml
var configYAML []byte

// Limits bound every buffer of a replay, so a huge history cannot exhaust memory.
type Limits struct {
	MaxLineBytes       int `yaml:"max_line_bytes"`
	MaxPending         int `yaml:"max_pending"`
	MaxOutputBytes     int `yaml:"max_output_bytes"`
	MaxShapes          int `yaml:"max_shapes"`
	MaxShapeRunes      int `yaml:"max_shape_runes"`
	MaxSources         int `yaml:"max_sources"`
	DefaultTop         int `yaml:"default_top"`
	MaxCompareExamples int `yaml:"max_compare_examples"`
}

// CodexConfig names the Codex tools and fields the parser understands.
type CodexConfig struct {
	ShellTools        []string `yaml:"shell_tools"`
	CommandFields     []string `yaml:"command_fields"`
	CwdFields         []string `yaml:"cwd_fields"`
	PatchTools        []string `yaml:"patch_tools"`
	PatchInputFields  []string `yaml:"patch_input_fields"`
	PatchFileMarkers  []string `yaml:"patch_file_markers"`
	PatchTool         string   `yaml:"patch_tool"`
	SearchTools       []string `yaml:"search_tools"`
	SearchTool        string   `yaml:"search_tool"`
	MCPPrefix         string   `yaml:"mcp_prefix"`
	ShellWrappers     []string `yaml:"shell_wrappers"`
	ShellWrapperFlags []string `yaml:"shell_wrapper_flags"`
}

// RootEnv names the variable that relocates an agent's data folder and the
// transcript folder below it.
type RootEnv struct {
	Env string `yaml:"env"`
	Sub string `yaml:"sub"`
}

// Config is the embedded data of the package.
type Config struct {
	Roots              map[string]string  `yaml:"roots"`
	RootEnv            map[string]RootEnv `yaml:"root_env"`
	FileSuffix         string             `yaml:"file_suffix"`
	CodexFilePrefix    string             `yaml:"codex_file_prefix"`
	Limits             Limits             `yaml:"limits"`
	ShapeFields        []string           `yaml:"shape_fields"`
	HomePatterns       []string           `yaml:"home_patterns"`
	HomePlaceholder    string             `yaml:"home_placeholder"`
	ProjectPlaceholder string             `yaml:"project_placeholder"`
	Codex              CodexConfig        `yaml:"codex"`

	homeRE []*regexp.Regexp
}

func (c Config) validate() error {
	for _, n := range []int{
		c.Limits.MaxLineBytes, c.Limits.MaxPending, c.Limits.MaxOutputBytes, c.Limits.MaxShapes,
		c.Limits.MaxShapeRunes, c.Limits.MaxSources, c.Limits.DefaultTop, c.Limits.MaxCompareExamples,
	} {
		if n <= 0 {
			return errors.New("replay data: every limit must be positive")
		}
	}
	if c.Roots["claude"] == "" || c.Roots["codex"] == "" || c.FileSuffix == "" {
		return errors.New("replay data: roots and file_suffix are required")
	}
	return nil
}

// DefaultConfig loads and validates the embedded data.
func DefaultConfig() (Config, error) {
	var c Config
	if err := yaml.Unmarshal(configYAML, &c); err != nil {
		return Config{}, fmt.Errorf("replay data: %w", err)
	}
	if err := c.validate(); err != nil {
		return Config{}, err
	}
	for _, p := range c.HomePatterns {
		re, err := regexp.Compile(p)
		if err != nil {
			return Config{}, fmt.Errorf("replay data: home pattern %q: %w", p, err)
		}
		c.homeRE = append(c.homeRE, re)
	}
	return c, nil
}
