package anchor

import (
	"bytes"
	_ "embed" // anchor.yaml is part of the binary.
	"errors"
	"fmt"
	"io"
	"io/fs"
	"time"

	"go.yaml.in/yaml/v3"
)

//go:embed data/anchor.yaml
var anchorYAML []byte

// Config is the typed form of data/anchor.yaml.
type Config struct {
	Version int `yaml:"version"`
	Files   struct {
		Anchors    string      `yaml:"anchors"`
		Key        string      `yaml:"key"`
		Public     string      `yaml:"public"`
		AnchorMode fs.FileMode `yaml:"anchor_mode"`
		KeyMode    fs.FileMode `yaml:"key_mode"`
		PublicMode fs.FileMode `yaml:"public_mode"`
		DirMode    fs.FileMode `yaml:"dir_mode"`
	} `yaml:"files"`
	MaxAge     time.Duration `yaml:"max_age"`
	TimeLayout string        `yaml:"time_layout"`
	Shell      string        `yaml:"shell"`
	Keychain   struct {
		Service      string `yaml:"service"`
		Account      string `yaml:"account"`
		SecurityTool string `yaml:"security_tool"`
		SecretTool   string `yaml:"secret_tool"`
	} `yaml:"keychain"`
}

// DefaultConfig returns the embedded, validated configuration.
func DefaultConfig() (Config, error) { return ParseConfig(anchorYAML) }

// ParseConfig decodes YAML with unknown keys rejected and validates the result.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("anchor config: %w", err)
	}
	return c, c.validate()
}

func (c Config) validate() error {
	names := []string{
		c.Files.Anchors, c.Files.Key, c.Files.Public, c.TimeLayout, c.Shell,
		c.Keychain.Service, c.Keychain.Account, c.Keychain.SecurityTool, c.Keychain.SecretTool,
	}
	for _, n := range names {
		if n == "" {
			return errors.New("anchor config: a name or layout is empty")
		}
	}
	if c.Version < 1 || c.MaxAge <= 0 {
		return errors.New("anchor config: version and max_age must be positive")
	}
	if c.Files.KeyMode&0o077 != 0 {
		return errors.New("anchor config: key_mode must be private")
	}
	return nil
}
