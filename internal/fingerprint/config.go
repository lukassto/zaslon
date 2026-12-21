package fingerprint

import (
	"bytes"
	_ "embed" // the thresholds are part of the binary, so they can never be missing.
	"errors"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed data/fingerprint.yml
var defaultYAML []byte

// Class names the kind of evidence a value came from. Each class has its own
// thresholds.
type Class int

const (
	// ClassFinding is a span that the secret redactor reported.
	ClassFinding Class = iota
	// ClassCredentialFile is a token of a file that the credential catalogue names.
	ClassCredentialFile
)

// Threshold is the least a value must have to be fingerprinted.
type Threshold struct {
	MinLen     int     `yaml:"min_len"`
	MinEntropy float64 `yaml:"min_entropy"`
	// SkipWords drops values made of words alone, see wordLike.
	SkipWords bool `yaml:"skip_words"`
}

// Config is the typed form of data/fingerprint.yml.
type Config struct {
	FileSuffix string `yaml:"file_suffix"`
	Limits     struct {
		MaxEntries int `yaml:"max_entries"`
		MaxLengths int `yaml:"max_lengths"`
		MaxWindow  int `yaml:"max_window"`
		MaxText    int `yaml:"max_text"`
		MaxTotal   int `yaml:"max_total"`
		KeyBytes   int `yaml:"key_bytes"`
		IDBytes    int `yaml:"id_bytes"`
	} `yaml:"limits"`
	Values struct {
		Finding        Threshold `yaml:"finding"`
		CredentialFile Threshold `yaml:"credential_file"`
		Separators     string    `yaml:"separators"`
		WordJoiners    string    `yaml:"word_joiners"`
		Dotenv         struct {
			PublicPrefixes []string `yaml:"public_prefixes"`
			URLSchemes     []string `yaml:"url_schemes"`
		} `yaml:"dotenv"`
	} `yaml:"values"`
	Tools struct {
		Outbound         []string `yaml:"outbound"`
		OutboundPrefixes []string `yaml:"outbound_prefixes"`
		FileWriters      []string `yaml:"file_writers"`
		FileReaders      []string `yaml:"file_readers"`
	} `yaml:"tools"`
}

// DefaultConfig returns the embedded data.
func DefaultConfig() (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(defaultYAML))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return c, fmt.Errorf("fingerprint data: %w", err)
	}
	return c, c.Validate()
}

// Validate rejects limits that would make the search unbounded or useless.
func (c Config) Validate() error {
	l := c.Limits
	for name, v := range map[string]int{
		"max_entries": l.MaxEntries, "max_lengths": l.MaxLengths, "max_window": l.MaxWindow,
		"max_text": l.MaxText, "max_total": l.MaxTotal, "key_bytes": l.KeyBytes, "id_bytes": l.IDBytes,
		"values.finding.min_len": c.Values.Finding.MinLen, "values.credential_file.min_len": c.Values.CredentialFile.MinLen,
	} {
		if v < 1 {
			return fmt.Errorf("fingerprint data: %s must be positive", name)
		}
	}
	if l.KeyBytes < 16 || l.IDBytes > 32 {
		return errors.New("fingerprint data: key_bytes must be at least 16 and id_bytes at most 32")
	}
	return c.validateValues()
}

func (c Config) validateValues() error {
	if c.FileSuffix == "" || strings.ContainsAny(c.FileSuffix, `/\`) || c.Values.Separators == "" {
		return errors.New("fingerprint data: file_suffix and separators must be set")
	}
	for _, t := range []Threshold{c.Values.Finding, c.Values.CredentialFile} {
		if t.MinLen > c.Limits.MaxWindow || t.MinEntropy < 0 {
			return errors.New("fingerprint data: threshold out of range")
		}
	}
	return nil
}

func (c Config) threshold(class Class) Threshold {
	if class == ClassCredentialFile {
		return c.Values.CredentialFile
	}
	return c.Values.Finding
}
