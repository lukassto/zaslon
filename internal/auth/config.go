package auth

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // G505: SHA-1 is what RFC 6238 authenticator apps use by default, the YAML can choose SHA-256.
	"crypto/sha256"
	_ "embed" // auth.yaml is part of the binary.
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"regexp"
	"time"

	"go.yaml.in/yaml/v3"
)

//go:embed data/auth.yaml
var authYAML []byte

// Config is the typed form of data/auth.yaml.
type Config struct {
	Version int `yaml:"version"`
	Files   struct {
		State   string      `yaml:"state"`
		Secret  string      `yaml:"secret"`
		Mode    fs.FileMode `yaml:"mode"`
		DirMode fs.FileMode `yaml:"dir_mode"`
	} `yaml:"files"`
	TOTP struct {
		Algorithm   string         `yaml:"algorithm"`
		Digits      int            `yaml:"digits"`
		Period      time.Duration  `yaml:"period"`
		Skew        int            `yaml:"skew"`
		SecretBytes map[string]int `yaml:"secret_bytes"`
		Issuer      string         `yaml:"issuer"`
		Account     string         `yaml:"account"`
	} `yaml:"totp"`
	Passphrase struct {
		Hash       string `yaml:"hash"`
		Iterations int    `yaml:"iterations"`
		SaltBytes  int    `yaml:"salt_bytes"`
		KeyBytes   int    `yaml:"key_bytes"`
		MinLength  int    `yaml:"min_length"`
	} `yaml:"passphrase"`
	Backoff struct {
		FreeAttempts int           `yaml:"free_attempts"`
		Base         time.Duration `yaml:"base"`
		Max          time.Duration `yaml:"max"`
	} `yaml:"backoff"`
	Keychain struct {
		Service      string `yaml:"service"`
		Account      string `yaml:"account"`
		SecurityTool string `yaml:"security_tool"`
		SecretTool   string `yaml:"secret_tool"`
	} `yaml:"keychain"`
}

// hashFor maps the names allowed in the YAML to their constructors. It
// returns nil for any other name.
func hashFor(name string) func() hash.Hash {
	switch name {
	case "sha1":
		return sha1.New
	case "sha256":
		return sha256.New
	}
	return nil
}

// plainName is what an issuer or account may contain, so the otpauth URI
// needs no escaping.
var plainName = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// DefaultConfig returns the embedded, validated configuration.
func DefaultConfig() (Config, error) { return ParseConfig(authYAML) }

// ParseConfig decodes YAML with unknown keys rejected and validates the result.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("auth config: %w", err)
	}
	return c, c.validate()
}

func (c Config) validate() error {
	for _, check := range []func() string{c.checkNames, c.checkTOTP, c.checkPassphrase, c.checkBackoff} {
		if problem := check(); problem != "" {
			return errors.New("auth config: " + problem)
		}
	}
	return nil
}

func (c Config) checkNames() string {
	if c.Version < 1 {
		return "version must be positive"
	}
	for _, n := range []string{c.Files.State, c.Files.Secret, c.Keychain.Service, c.Keychain.Account, c.Keychain.SecurityTool, c.Keychain.SecretTool} {
		if n == "" {
			return "a file or tool name is empty"
		}
	}
	if c.Files.Mode&0o077 != 0 {
		return "files.mode must be private"
	}
	return ""
}

func (c Config) checkTOTP() string {
	t := c.TOTP
	switch {
	case hashFor(t.Algorithm) == nil:
		return "totp.algorithm must be sha1 or sha256"
	case t.Digits < 6 || t.Digits > 9 || t.Period < time.Second || t.Skew < 0 || t.SecretBytes[t.Algorithm] < 16:
		return "totp digits, period, skew or secret size is out of range"
	case !plainName.MatchString(t.Issuer) || !plainName.MatchString(t.Account):
		return "totp issuer and account must be plain names"
	}
	return ""
}

func (c Config) checkPassphrase() string {
	p := c.Passphrase
	switch {
	case hashFor(p.Hash) == nil:
		return "passphrase.hash must be sha1 or sha256"
	case p.Iterations < 1 || p.SaltBytes < 8 || p.KeyBytes < 16 || p.MinLength < 1:
		return "passphrase parameters are out of range"
	}
	return ""
}

func (c Config) checkBackoff() string {
	b := c.Backoff
	if b.FreeAttempts < 0 || b.Base <= 0 || b.Max < b.Base {
		return "backoff parameters are out of range"
	}
	return ""
}
