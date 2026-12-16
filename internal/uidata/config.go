package uidata

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"

	"go.yaml.in/yaml/v3"
)

//go:embed data/uidata.yaml
var configYAML []byte

//go:embed data/schema.sql
var schemaSQL string

// Config holds every limit of the index. The values live in data/uidata.yaml.
type Config struct {
	Version int `yaml:"version"`
	Index   struct {
		File          string      `yaml:"file"`
		FileMode      fs.FileMode `yaml:"file_mode"`
		BusyTimeoutMs int         `yaml:"busy_timeout_ms"`
		BatchRows     int         `yaml:"batch_rows"`
	} `yaml:"index"`
	Paging struct {
		DefaultLimit  int `yaml:"default_limit"`
		MaxLimit      int `yaml:"max_limit"`
		FacetValues   int `yaml:"facet_values"`
		SessionEvents int `yaml:"session_events"`
	} `yaml:"paging"`
	Overview struct {
		DefaultDays int `yaml:"default_days"`
		MaxDays     int `yaml:"max_days"`
		TopN        int `yaml:"top_n"`
	} `yaml:"overview"`
	Query struct {
		MaxRows      int `yaml:"max_rows"`
		DefaultLimit int `yaml:"default_limit"`
		TimeoutMs    int `yaml:"timeout_ms"`
		MaxSQLBytes  int `yaml:"max_sql_bytes"`
		// MaxCellBytes is the longest string, blob or row SQLite may build, set as
		// its length limit on the connection. LIMIT caps rows only, so without it
		// one row such as hex(zeroblob(500000000)) could fill the memory.
		MaxCellBytes int `yaml:"max_cell_bytes"`
		// MaxResultBytes caps the text of one whole result.
		MaxResultBytes int `yaml:"max_result_bytes"`
	} `yaml:"query"`
	Search struct {
		MaxTerms     int `yaml:"max_terms"`
		MaxTermBytes int `yaml:"max_term_bytes"`
		// RuleExamples and SessionExamples are how many calls a rule group and
		// a session group of a search show.
		RuleExamples    int `yaml:"rule_examples"`
		SessionExamples int `yaml:"session_examples"`
	} `yaml:"search"`
	Export struct {
		// MaxRows is the most rows one export holds, the newest ones of the selection.
		MaxRows int `yaml:"max_rows"`
	} `yaml:"export"`
}

// DefaultConfig decodes the embedded configuration.
func DefaultConfig() (Config, error) { return ParseConfig(configYAML) }

// ParseConfig decodes strictly and validates.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("uidata: decode config: %w", err)
	}
	return c, c.Validate()
}

// Validate rejects a configuration that cannot work.
func (c Config) Validate() error {
	checks := []struct {
		bad bool
		msg string
	}{
		{c.Version != 1, "config version must be 1"},
		{c.Index.File == "" || c.Index.BatchRows < 1 || c.Index.BusyTimeoutMs < 1, "index settings are incomplete"},
		{c.pagingBad(), "paging limits are inconsistent"},
		{c.Overview.DefaultDays < 1 || c.Overview.MaxDays < c.Overview.DefaultDays || c.Overview.TopN < 1, "overview limits are inconsistent"},
		{c.queryBad(), "query limits are inconsistent"},
		{c.Export.MaxRows < 1, "export limit is missing"},
		{c.Search.MaxTerms < 1 || c.Search.MaxTermBytes < 1 || c.Search.RuleExamples < 1 || c.Search.SessionExamples < 1, "search limits are inconsistent"},
	}
	for _, ch := range checks {
		if ch.bad {
			return errors.New("uidata: " + ch.msg)
		}
	}
	return nil
}

func (c Config) pagingBad() bool {
	return c.Paging.DefaultLimit < 1 || c.Paging.MaxLimit < c.Paging.DefaultLimit || c.Paging.FacetValues < 1 || c.Paging.SessionEvents < 1
}

func (c Config) queryBad() bool {
	return c.Query.MaxRows < 1 || c.Query.DefaultLimit < 1 || c.Query.DefaultLimit > c.Query.MaxRows || c.Query.TimeoutMs < 1 || c.Query.MaxSQLBytes < 1 || c.Query.MaxCellBytes < 1 || c.Query.MaxResultBytes < c.Query.MaxCellBytes
}
