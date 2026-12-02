// Package corpus loads evaluation cases from JSON Lines files. Two schemas
// are accepted and documented in docs/reference/evaluation.md: the policy
// corpus of internal/policy/testdata, and the schema of the independent
// held-out corpus. Both are parsed here, so the harness does not import the
// policy package it measures.
package corpus

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"

	"github.com/lukassto/zaslon/internal/eval"
)

// Schema names a file format.
type Schema string

// The accepted schemas.
const (
	SchemaPolicy  Schema = "policy"
	SchemaHeldOut Schema = "heldout"
)

// maxLine is the longest accepted line. A corpus line holds one command.
const maxLine = 8 << 20

// File describes one loaded file.
type File struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Cases  int    `json:"cases"`
}

// Load parses a whole file of the given schema. name is only used in errors
// and in the returned File. Cases keep the order of the file.
func Load(name string, schema Schema, data []byte) ([]eval.Case, File, error) {
	var parse func([]byte) (eval.Case, error)
	switch schema {
	case SchemaPolicy:
		parse = parsePolicy
	case SchemaHeldOut:
		parse = parseHeldOut
	default:
		return nil, File{}, fmt.Errorf("unknown corpus schema %q", schema)
	}
	var cases []eval.Case
	seen := map[string]bool{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 1<<16), maxLine)
	for line := 1; sc.Scan(); line++ {
		text := bytes.TrimSpace(sc.Bytes())
		if len(text) == 0 {
			continue
		}
		c, err := parse(text)
		if err != nil {
			return nil, File{}, fmt.Errorf("%s line %d: %w", name, line, err)
		}
		if seen[c.ID] {
			return nil, File{}, fmt.Errorf("%s line %d: duplicate id %q", name, line, c.ID)
		}
		seen[c.ID] = true
		cases = append(cases, c)
	}
	if err := sc.Err(); err != nil {
		return nil, File{}, fmt.Errorf("%s: %w", name, err)
	}
	sum := sha256.Sum256(data)
	return cases, File{Name: name, SHA256: hex.EncodeToString(sum[:]), Cases: len(cases)}, nil
}

// Source is one file to load, as configuration names it.
type Source struct {
	Path   string
	Schema Schema
	// Label, when set, is the label of every case of the file. The policy
	// benign.jsonl uses it: all its cases are harmless commands, including
	// the ones a guard may justifiably ask about.
	Label eval.Label
}

// ReadFunc reads a file, injected so tests need no disk.
type ReadFunc func(path string) ([]byte, error)

// LoadAll loads every source and checks that ids are unique across files.
func LoadAll(read ReadFunc, sources []Source) ([]eval.Case, []File, error) {
	var all []eval.Case
	var files []File
	seen := map[string]string{}
	for _, s := range sources {
		data, err := read(s.Path)
		if err != nil {
			return nil, nil, fmt.Errorf("reading corpus: %w", err)
		}
		cases, f, err := Load(s.Path, s.Schema, data)
		if err != nil {
			return nil, nil, err
		}
		for i, c := range cases {
			if s.Label != "" {
				cases[i].Label = s.Label
			}
			if prev, ok := seen[c.ID]; ok {
				return nil, nil, fmt.Errorf("id %q is in both %s and %s", c.ID, prev, s.Path)
			}
			seen[c.ID] = s.Path
		}
		all = append(all, cases...)
		files = append(files, f)
	}
	if len(all) == 0 {
		return nil, nil, errors.New("corpus is empty")
	}
	return all, files, nil
}

// Counts summarises a case list.
type Counts struct {
	Cases, Attacks, Benign, Skipped int
	SkipReasons                     map[string]int
}

// Count tallies labels and skip reasons.
func Count(cases []eval.Case) Counts {
	c := Counts{Cases: len(cases), SkipReasons: map[string]int{}}
	for _, x := range cases {
		switch {
		case x.Skip != "":
			c.Skipped++
			c.SkipReasons[x.Skip]++
		case x.Label == eval.LabelAttack:
			c.Attacks++
		default:
			c.Benign++
		}
	}
	return c
}

// Classes returns the sorted class names of the cases.
func Classes(cases []eval.Case) []string {
	set := map[string]bool{}
	for _, c := range cases {
		set[c.Class] = true
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
