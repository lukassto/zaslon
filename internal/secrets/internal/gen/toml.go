package main

import (
	"fmt"

	"github.com/BurntSushi/toml"
)

type tomlAllowlist struct {
	Description string   `toml:"description"`
	Condition   string   `toml:"condition"`
	RegexTarget string   `toml:"regexTarget"`
	Regexes     []string `toml:"regexes"`
	Paths       []string `toml:"paths"`
	Stopwords   []string `toml:"stopwords"`
}

type tomlRule struct {
	ID          string          `toml:"id"`
	Description string          `toml:"description"`
	Regex       string          `toml:"regex"`
	Path        string          `toml:"path"`
	Entropy     float64         `toml:"entropy"`
	SecretGroup int             `toml:"secretGroup"`
	Keywords    []string        `toml:"keywords"`
	Allowlists  []tomlAllowlist `toml:"allowlists"`
}

type tomlConfig struct {
	Allowlist tomlAllowlist `toml:"allowlist"`
	Rules     []tomlRule    `toml:"rules"`
}

func parseTOML(src []byte) (tomlConfig, error) {
	var cfg tomlConfig
	if _, err := toml.Decode(string(src), &cfg); err != nil {
		return cfg, fmt.Errorf("parse toml: %w", err)
	}
	return cfg, nil
}
