// Package guarantees holds the guarantee matrix as data and renders it as the
// page docs/reference/guarantees.md. A test checks every test name and every
// document anchor in the data against the repository, so the matrix cannot
// drift from what backs it.
package guarantees

import (
	"bytes"
	_ "embed" // guarantees.yml is part of the binary.
	"errors"
	"fmt"

	"go.yaml.in/yaml/v3"
)

//go:embed guarantees.yml
var dataYAML []byte

// Level names how far a promise goes.
type Level struct {
	Label   string `yaml:"label"`
	Meaning string `yaml:"meaning"`
}

// Column is one setup of the matrix.
type Column struct {
	ID      string `yaml:"id"`
	Label   string `yaml:"label"`
	Meaning string `yaml:"meaning"`
}

// Evidence is what backs a cell: tests as "package:TestName" and documents
// as a path with an optional #anchor.
type Evidence struct {
	Tests []string `yaml:"tests"`
	Docs  []string `yaml:"docs"`
}

// Cell is the promise of one protection in one setup.
type Cell struct {
	Level    string   `yaml:"level"`
	Note     string   `yaml:"note"`
	Evidence []string `yaml:"evidence"`
}

// Row is one protection.
type Row struct {
	ID    string          `yaml:"id"`
	Label string          `yaml:"label"`
	What  string          `yaml:"what"`
	Cells map[string]Cell `yaml:"cells"`
}

// Matrix is the whole data file.
type Matrix struct {
	Title    string              `yaml:"title"`
	Intro    string              `yaml:"intro"`
	Levels   map[string]Level    `yaml:"levels"`
	Columns  []Column            `yaml:"columns"`
	Evidence map[string]Evidence `yaml:"evidence"`
	Rows     []Row               `yaml:"rows"`
}

// Load parses and validates the embedded data.
func Load() (Matrix, error) { return parse(dataYAML) }

func parse(data []byte) (Matrix, error) {
	var m Matrix
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&m); err != nil {
		return Matrix{}, fmt.Errorf("guarantees: %w", err)
	}
	if err := m.validate(); err != nil {
		return Matrix{}, fmt.Errorf("guarantees: %w", err)
	}
	return m, nil
}

// validate makes sure every cell exists, names a known level and cites known
// evidence, and that no cell is without evidence.
func (m Matrix) validate() error {
	var errs []error
	if m.Title == "" || len(m.Levels) == 0 || len(m.Columns) == 0 || len(m.Rows) == 0 {
		return errors.New("title, levels, columns and rows must be set")
	}
	seen := map[string]bool{}
	for _, r := range m.Rows {
		if r.ID == "" || r.Label == "" || r.What == "" || seen[r.ID] {
			errs = append(errs, fmt.Errorf("row %q needs a unique id, a label and a description", r.ID))
		}
		seen[r.ID] = true
		errs = append(errs, m.validateRow(r)...)
	}
	return errors.Join(errs...)
}

func (m Matrix) validateRow(r Row) []error {
	var errs []error
	for _, c := range m.Columns {
		errs = append(errs, m.validateCell(r.ID, c.ID, r.Cells[c.ID])...)
	}
	if len(r.Cells) != len(m.Columns) {
		errs = append(errs, fmt.Errorf("row %s has cells for unknown columns", r.ID))
	}
	return errs
}

func (m Matrix) validateCell(row, col string, c Cell) []error {
	var errs []error
	where := row + "/" + col
	if _, ok := m.Levels[c.Level]; !ok {
		errs = append(errs, fmt.Errorf("%s: unknown level %q", where, c.Level))
	}
	if c.Note == "" || len(c.Evidence) == 0 {
		errs = append(errs, fmt.Errorf("%s: a cell needs a note and evidence", where))
	}
	for _, id := range c.Evidence {
		if _, ok := m.Evidence[id]; !ok {
			errs = append(errs, fmt.Errorf("%s: unknown evidence %q", where, id))
		}
	}
	return errs
}
