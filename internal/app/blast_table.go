package app

import (
	"bytes"
	_ "embed" // blast.yml is part of the binary, so a missing file cannot mean "no measurement".
	"errors"
	"fmt"

	"go.yaml.in/yaml/v3"
)

//go:embed data/blast.yml
var blastYAML []byte

// treeCommand says how one command's operands are read.
type treeCommand struct {
	Message          string   `yaml:"message"`
	RecursiveLetters string   `yaml:"recursive_letters"`
	RecursiveLong    []string `yaml:"recursive_long"`
	AlwaysTree       bool     `yaml:"always_tree"`
	DropLast         bool     `yaml:"drop_last"`
	SkipOperands     int      `yaml:"skip_operands"`
	ValueFlags       []string `yaml:"value_flags"`
}

type gitTable struct {
	Command        string   `yaml:"command"`
	ValueFlags     []string `yaml:"value_flags"`
	DirFlag        string   `yaml:"dir_flag"`
	GitDirFlag     string   `yaml:"git_dir_flag"`
	WorkTreeFlag   string   `yaml:"work_tree_flag"`
	CleanVerbs     []string `yaml:"clean_verbs"`
	CleanMessage   string   `yaml:"clean_message"`
	DiscardMessage string   `yaml:"discard_message"`
	PushVerb       string   `yaml:"push_verb"`
	PushValueFlags []string `yaml:"push_value_flags"`
	HeadsPrefix    string   `yaml:"heads_prefix"`
}

// blastTable is the parsed blast.yml.
type blastTable struct {
	Tree           map[string]treeCommand `yaml:"tree_commands"`
	Git            gitTable               `yaml:"git"`
	WriteRedirects []string               `yaml:"write_redirects"`
}

func loadBlastTable(data []byte) (blastTable, error) {
	var t blastTable
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&t); err != nil {
		return blastTable{}, fmt.Errorf("app blast: %w", err)
	}
	if len(t.Tree) == 0 || t.Git.Command == "" {
		return blastTable{}, errors.New("app blast: tree_commands and git are required")
	}
	return t, nil
}
