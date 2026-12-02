package decode

import (
	"bytes"
	_ "embed" // decode.yml is part of the binary, so the decoders can never lack their data.
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

//go:embed data/decode.yml
var defaultYAML []byte

// Config is the typed form of data/decode.yml.
type Config struct {
	MaxDepth        int               `yaml:"max_depth"`
	MaxScan         int               `yaml:"max_scan"`
	MaxAttempts     int               `yaml:"max_attempts"`
	MaxDecodedBytes int               `yaml:"max_decoded_bytes"`
	MaxSpan         int               `yaml:"max_span"`
	MinSpan         int               `yaml:"min_span"`
	MinPrintable    float64           `yaml:"min_printable"`
	Codecs          []string          `yaml:"codecs"`
	Terminal        []string          `yaml:"terminal"`
	Alphabets       map[string]string `yaml:"alphabets"`
	Patterns        map[string]string `yaml:"patterns"`
	Reverse         struct {
		MinDigits int `yaml:"min_digits"`
	} `yaml:"reverse"`
	UTF16 struct {
		MinChars int `yaml:"min_chars"`
	} `yaml:"utf16"`
	Invisible [][2]int `yaml:"invisible"`
}

// DefaultConfig returns the embedded data.
func DefaultConfig() (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(defaultYAML))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return c, fmt.Errorf("decode data: %w", err)
	}
	return c, nil
}

// validate rejects limits that would make the decoders unbounded or useless.
func (c Config) validate() error {
	for name, v := range map[string]int{
		"max_depth": c.MaxDepth, "max_scan": c.MaxScan, "max_attempts": c.MaxAttempts,
		"max_decoded_bytes": c.MaxDecodedBytes, "max_span": c.MaxSpan, "min_span": c.MinSpan,
		"utf16.min_chars": c.UTF16.MinChars,
	} {
		if v < 1 {
			return fmt.Errorf("decode data: %s must be at least 1", name)
		}
	}
	if c.MinPrintable <= 0 || c.MinPrintable > 1 {
		return errors.New("decode data: min_printable must be in (0, 1]")
	}
	return nil
}

// pattern returns a compiled pattern with {MIN} and {JOINT} filled in.
func (c Config) pattern(name string) (*regexp.Regexp, error) {
	src, ok := c.Patterns[name]
	if !ok || src == "" {
		return nil, fmt.Errorf("decode data: pattern %s is missing", name)
	}
	src = strings.ReplaceAll(src, "{JOINT}", c.Patterns["joint"])
	src = strings.ReplaceAll(src, "{MIN}", strconv.Itoa(c.MinSpan))
	re, err := regexp.Compile(src)
	if err != nil {
		return nil, fmt.Errorf("decode data: pattern %s: %w", name, err)
	}
	return re, nil
}

// invisibleSet returns a lookup for the removed characters.
func (c Config) invisibleSet() (func(rune) bool, error) {
	for i, rg := range c.Invisible {
		if rg[0] > rg[1] || rg[0] < 0 || rg[1] > unicode.MaxRune {
			return nil, fmt.Errorf("decode data: invisible range #%d is invalid", i+1)
		}
	}
	ranges := c.Invisible
	return func(r rune) bool {
		for _, rg := range ranges {
			if int(r) >= rg[0] && int(r) <= rg[1] {
				return true
			}
		}
		return false
	}, nil
}
