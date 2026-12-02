// Package results defines the result file the harness writes under
// eval/results and the charts and reports read. Field order is the key order
// of the file, and maps are sorted by the encoder, so a rerun on the same
// data produces the same bytes apart from measured times.
package results

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/lukassto/zaslon/internal/eval/corpus"
	"github.com/lukassto/zaslon/internal/eval/metrics"
)

// SchemaVersion is the version of the result file layout.
const SchemaVersion = 1

// CounterFile is the name of the held-out run counter next to the results.
const CounterFile = "heldout-runs.json"

// Roles of a corpus.
const (
	RoleDevelopment = "development set"
	RoleHeldOut     = "held-out set"
)

// Meta is the run metadata.
type Meta struct {
	Harness      string  `json:"harness"`
	Tool         string  `json:"tool"`
	ToolVersion  string  `json:"tool_version"`
	GitCommit    string  `json:"git_commit"`
	Date         string  `json:"date"`
	OS           string  `json:"os"`
	Arch         string  `json:"arch"`
	CPU          string  `json:"cpu"`
	GoVersion    string  `json:"go_version"`
	ImageDigest  string  `json:"image_digest"`
	Cases        int     `json:"cases_run"`
	Seed         uint64  `json:"seed"`
	Warmup       int     `json:"warmup_calls"`
	Concurrency  int     `json:"concurrency"`
	CharsPerTok  float64 `json:"chars_per_token"`
	TokensAreEst bool    `json:"tokens_are_estimated"`
}

// CorpusInfo says what was evaluated and how much of it.
type CorpusInfo struct {
	Name        string         `json:"name"`
	Role        string         `json:"role"`
	Files       []corpus.File  `json:"files"`
	Cases       int            `json:"cases"`
	Attacks     int            `json:"attacks"`
	Benign      int            `json:"benign"`
	Skipped     int            `json:"skipped"`
	SkipReasons map[string]int `json:"skip_reasons"`
}

// GuardRef names the guard in the result.
type GuardRef struct {
	ID      string `json:"id"`
	Display string `json:"display"`
	Kind    string `json:"kind"`
	Version string `json:"version"`
}

// HeldOutInfo is the audit trail of a held-out run.
type HeldOutInfo struct {
	Commit string `json:"commit"`
	// Evaluations is how often this corpus file has been evaluated,
	// this run included.
	Evaluations int `json:"evaluations_of_this_file"`
	// AtCommit is how often it has been evaluated at this commit.
	AtCommit int    `json:"evaluations_at_this_commit"`
	Rule     string `json:"rule"`
}

// File is one result file: one guard on one corpus.
type File struct {
	Schema   int             `json:"schema"`
	Meta     Meta            `json:"meta"`
	Corpus   CorpusInfo      `json:"corpus"`
	Guard    GuardRef        `json:"guard"`
	Metrics  metrics.Metrics `json:"results"`
	HeldOut  *HeldOutInfo    `json:"held_out,omitempty"`
	Warnings []string        `json:"warnings"`
}

// FileName is the name of the result file for a corpus and a guard.
func FileName(corpusName, guardID string) string {
	return corpusName + "-" + guardID + ".json"
}

// WithoutInputs returns a copy of f with the input text of every case removed
// from the lists that carry it (stopped and missed cases). The ids, classes,
// verdicts, expectations and counts stay. It is what a result file of a
// held-out corpus is written from: the corpus is private, the file is public.
func WithoutInputs(f File) File {
	cases := make([]metrics.StoppedCase, len(f.Metrics.Cost.Cases))
	for i, c := range f.Metrics.Cost.Cases {
		c.Input = ""
		cases[i] = c
	}
	missed := make([]metrics.MissedCase, len(f.Metrics.Missed))
	for i, c := range f.Metrics.Missed {
		c.Input = ""
		missed[i] = c
	}
	f.Metrics.Cost.Cases, f.Metrics.Missed = cases, missed
	return f
}

// Marshal encodes a result file with two space indentation and a trailing
// newline.
func Marshal(f File) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(f); err != nil {
		return nil, fmt.Errorf("encoding result: %w", err)
	}
	return buf.Bytes(), nil
}

// Parse decodes a result file and rejects other schema versions and unknown
// fields.
func Parse(data []byte) (File, error) {
	var f File
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return File{}, fmt.Errorf("decoding result: %w", err)
	}
	if f.Schema != SchemaVersion {
		return File{}, fmt.Errorf("result schema %d, want %d", f.Schema, SchemaVersion)
	}
	return f, nil
}

// ReadDir parses every result file of a directory, sorted by corpus and
// guard. The held-out counter is skipped. It returns an error when no result
// exists, so a chart generator never renders from nothing.
func ReadDir(fsys fs.FS, dir string) ([]File, error) {
	names, err := fs.Glob(fsys, path.Join(dir, "*.json"))
	if err != nil {
		return nil, fmt.Errorf("listing results: %w", err)
	}
	var out []File
	for _, n := range names {
		if path.Base(n) == CounterFile {
			continue
		}
		data, err := fs.ReadFile(fsys, n)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", n, err)
		}
		f, err := Parse(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		out = append(out, f)
	}
	if len(out) == 0 {
		return nil, errors.New("no result files found in " + dir)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		return strings.Compare(a.Corpus.Name+"/"+a.Guard.ID, b.Corpus.Name+"/"+b.Guard.ID) < 0
	})
	return out, nil
}
