package settings

import (
	"errors"
	"slices"
)

// PostureConfig is the data of the [Posture] reading: which rules count as
// wide and which scopes a host setting can take effect from.
type PostureConfig struct {
	WideTools        []string `yaml:"wide_tools"`
	ShellTools       []string `yaml:"shell_tools"`
	RiskyCommands    []string `yaml:"risky_commands"`
	BypassModes      []string `yaml:"bypass_modes"`
	BypassScopes     []Scope  `yaml:"bypass_scopes"`
	EditModes        []string `yaml:"edit_modes"`
	SkipPromptScopes []Scope  `yaml:"skip_prompt_scopes"`
}

func (p PostureConfig) validate() []error {
	if len(p.WideTools) == 0 || len(p.ShellTools) == 0 || len(p.RiskyCommands) == 0 ||
		len(p.BypassModes) == 0 || len(p.BypassScopes) == 0 || len(p.SkipPromptScopes) == 0 {
		return []error{errors.New("posture lists must not be empty")}
	}
	return nil
}

func (p PostureConfig) isBypass(mode string) bool { return slices.Contains(p.BypassModes, mode) }
