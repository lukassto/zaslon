package secrets

import (
	"fmt"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// Limits are the numeric bounds callers may tune, for example from their own
// configuration. A zero field keeps the default from the embedded data
// (data/limits.yml and data/paths.yml); a negative field is an error.
type Limits struct {
	// MaxInput is the number of leading bytes Redact scans; the rest becomes
	// one visible placeholder.
	MaxInput int `json:"max_input" yaml:"max_input" toml:"max_input"`
	// ChunkSize is the span of one regex pass.
	ChunkSize int `json:"chunk_size" yaml:"chunk_size" toml:"chunk_size"`
	// ChunkOverlap is how far a pass reads into the next chunk.
	ChunkOverlap int `json:"chunk_overlap" yaml:"chunk_overlap" toml:"chunk_overlap"`
	// MaxMatchesPerRule caps the matches of one rule per chunk, after which the
	// rest of the chunk is redacted.
	MaxMatchesPerRule int `json:"max_matches_per_rule" yaml:"max_matches_per_rule" toml:"max_matches_per_rule"`
	// MaxPasses bounds how often Redact repeats its pass on its own output
	// until nothing new is found. One means a single pass.
	MaxPasses int `json:"max_passes" yaml:"max_passes" toml:"max_passes"`
	// SeedWindow is how many bytes after a keyword a seeded rule may use.
	SeedWindow int `json:"seed_window" yaml:"seed_window" toml:"seed_window"`
	// MaxRepeatScan is the longest text that is searched for repeats of a
	// found secret.
	MaxRepeatScan int `json:"max_repeat_scan" yaml:"max_repeat_scan" toml:"max_repeat_scan"`
	// MaxPathLen is the longest path CredentialPath analyses; a longer one
	// counts as a match.
	MaxPathLen int `json:"max_path_len" yaml:"max_path_len" toml:"max_path_len"`
	// MaxBraceAlternatives bounds the expansion of {a,b} in paths.
	MaxBraceAlternatives int `json:"max_brace_alternatives" yaml:"max_brace_alternatives" toml:"max_brace_alternatives"`
}

// engineOverrides lists the fields that map onto limits.yml, by pointer.
func (l Limits) engineOverrides(base *spec.Limits) []struct {
	from int
	to   *int
} {
	return []struct {
		from int
		to   *int
	}{
		{l.MaxInput, &base.MaxInput},
		{l.ChunkSize, &base.ChunkSize},
		{l.ChunkOverlap, &base.ChunkOverlap},
		{l.MaxMatchesPerRule, &base.MaxMatchesPerRule},
		{l.MaxPasses, &base.MaxPasses},
		{l.SeedWindow, &base.SeedWindow},
		{l.MaxRepeatScan, &base.Repeat.MaxScan},
	}
}

// applyEngine merges the overrides into the engine limits and validates the result.
func (l Limits) applyEngine(base *spec.Limits) error {
	if err := l.check(); err != nil {
		return err
	}
	for _, o := range l.engineOverrides(base) {
		if o.from > 0 {
			*o.to = o.from
		}
	}
	if err := base.Validate(); err != nil {
		return fmt.Errorf("limits: %w", err)
	}
	return nil
}

// applyPaths merges the overrides into the path limits.
func (l Limits) applyPaths(base *spec.Paths) {
	if l.MaxPathLen > 0 {
		base.MaxPathLen = l.MaxPathLen
	}
	if l.MaxBraceAlternatives > 0 {
		base.MaxBraceAlternatives = l.MaxBraceAlternatives
	}
}

func (l Limits) check() error {
	for name, v := range map[string]int{
		"MaxInput": l.MaxInput, "ChunkSize": l.ChunkSize, "ChunkOverlap": l.ChunkOverlap,
		"MaxMatchesPerRule": l.MaxMatchesPerRule, "MaxPasses": l.MaxPasses, "SeedWindow": l.SeedWindow, "MaxRepeatScan": l.MaxRepeatScan,
		"MaxPathLen": l.MaxPathLen, "MaxBraceAlternatives": l.MaxBraceAlternatives,
	} {
		if v < 0 {
			return fmt.Errorf("limits: %s must not be negative, got %d", name, v)
		}
	}
	return nil
}
