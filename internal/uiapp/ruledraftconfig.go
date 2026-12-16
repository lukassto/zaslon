package uiapp

import "slices"

// RuleDraftConfig is the rule_draft section of data/uiapp.yaml.
type RuleDraftConfig struct {
	IDPrefix       string            `yaml:"id_prefix"`
	IDMaxBytes     int               `yaml:"id_max_bytes"`
	DefaultVerdict map[string]string `yaml:"default_verdict"`
	Verdicts       []string          `yaml:"verdicts"`
	Scopes         []string          `yaml:"scopes"`
	Widths         []string          `yaml:"widths"`
	ExtraArgument  string            `yaml:"extra_argument"`
	OtherWord      string            `yaml:"other_word"`
	OtherPrograms  []string          `yaml:"other_programs"`
	OutsideSuffix  string            `yaml:"outside_suffix"`
	ToolExamples   map[string]string `yaml:"tool_examples"`
}

// bad says the section cannot draft: every default must be one of the choices.
func (c RuleDraftConfig) bad() bool {
	return c.idBad() || c.exampleBad() || c.defaultsBad()
}

func (c RuleDraftConfig) idBad() bool {
	return c.IDPrefix == "" || c.IDMaxBytes < 16 || len(c.Verdicts) == 0 || len(c.Scopes) == 0 || len(c.Widths) == 0
}

func (c RuleDraftConfig) exampleBad() bool {
	return c.ExtraArgument == "" || c.OtherWord == "" || len(c.OtherPrograms) < 2 || c.OutsideSuffix == "" || len(c.ToolExamples) == 0
}

func (c RuleDraftConfig) defaultsBad() bool {
	for _, v := range c.DefaultVerdict {
		if !slices.Contains(c.Verdicts, v) {
			return true
		}
	}
	return len(c.DefaultVerdict) != len(c.Verdicts)
}
