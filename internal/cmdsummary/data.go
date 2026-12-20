package cmdsummary

import (
	"bytes"
	_ "embed" // summary.yml and texts.yml are part of the binary.
	"errors"
	"fmt"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/textcat"
)

//go:embed summary.yml
var dataYAML []byte

//go:embed texts.yml
var textsYAML []byte

// data is summary.yml.
type data struct {
	Limits struct {
		MessageRunes        int `yaml:"message_runes"`
		OperandRunes        int `yaml:"operand_runes"`
		OperandsListed      int `yaml:"operands_listed"`
		OperandsListedRunes int `yaml:"operands_listed_runes"`
		FlagsShown          int `yaml:"flags_shown"`
		ScriptPaths         int `yaml:"script_paths"`
		EnvValueRunes       int `yaml:"env_value_runes"`
		HostsListed         int `yaml:"hosts_listed"`
		ProgramRunes        int `yaml:"program_runes"`
	} `yaml:"limits"`
	SubcommandPrograms []string            `yaml:"subcommand_programs"`
	ValueFlags         map[string][]string `yaml:"value_flags"`
	CountOperands      []string            `yaml:"count_operands"`
	AddAllWords        []string            `yaml:"add_all_words"`
	MessageFlags       map[string][]string `yaml:"message_flags"`
	NetworkPrograms    []string            `yaml:"network_programs"`
	RemotePrograms     []string            `yaml:"remote_programs"`
	HostFirstPrograms  []string            `yaml:"host_first_programs"`
	PipeSinks          []string            `yaml:"pipe_sinks"`
	ElevatingWrappers  []string            `yaml:"elevating_wrappers"`
	FilterPrograms     []string            `yaml:"filter_programs"`
	WriteRedirects     []string            `yaml:"write_redirects"`
	QuietTargets       []string            `yaml:"quiet_targets"`
	Weights            struct {
		Danger  int `yaml:"danger"`
		Notable int `yaml:"notable"`
	} `yaml:"weights"`
	Rank           map[string]int `yaml:"rank"`
	UploadFlags    []string       `yaml:"upload_flags"`
	SensitivePaths []string       `yaml:"sensitive_paths"`
	Review         struct {
		ScriptAttentionWords []string `yaml:"script_attention_words"`
		TrivialLines         []string `yaml:"trivial_lines"`
		BlockLines           int      `yaml:"block_lines"`
	} `yaml:"review"`
	Bypass struct {
		Env   []string            `yaml:"env"`
		Flags map[string][]string `yaml:"flags"`
	} `yaml:"bypass"`
}

func loadData() (*data, *textcat.Catalog, error) {
	var d data
	dec := yaml.NewDecoder(bytes.NewReader(dataYAML))
	dec.KnownFields(true)
	if err := dec.Decode(&d); err != nil {
		return nil, nil, fmt.Errorf("command summary data: %w", err)
	}
	if !d.limitsValid() {
		return nil, nil, errors.New("command summary data: a limit is missing or too small")
	}
	cat, err := textcat.Parse(textsYAML, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("command summary texts: %w", err)
	}
	return &d, cat, nil
}

// limitsValid says every limit has a usable value.
func (d *data) limitsValid() bool {
	l := d.Limits
	for _, n := range []int{l.MessageRunes, l.OperandsListed, l.OperandsListedRunes, l.ScriptPaths, l.EnvValueRunes, l.HostsListed, l.ProgramRunes} {
		if n <= 0 {
			return false
		}
	}
	return l.OperandRunes >= 8 && l.FlagsShown >= 0 && d.Review.BlockLines > 0
}
