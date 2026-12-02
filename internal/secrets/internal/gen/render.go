package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// Build converts the upstream rule file and renders the data file. The output
// is a pure function of src and version.
func Build(src []byte, version string) ([]byte, error) {
	cfg, err := parseTOML(src)
	if err != nil {
		return nil, err
	}
	g, err := convert(cfg, src, version)
	if err != nil {
		return nil, err
	}
	return render(g)
}

// render writes compact JSON with one rule per line: small enough to decode
// fast at start-up, line oriented enough to review in a diff.
func render(g spec.GenRules) ([]byte, error) {
	var b bytes.Buffer
	head := spec.GenRules{Source: g.Source, InputSHA256: g.InputSHA256, Excluded: g.Excluded, GlobalAllow: g.GlobalAllow}
	headJSON, err := marshal(head)
	if err != nil {
		return nil, err
	}
	// Reuse the struct encoding for the header and splice the rules in line by line.
	prefix, ok := bytes.CutSuffix(headJSON, []byte(`,"rules":null}`))
	if !ok {
		return nil, errors.New("unexpected header encoding")
	}
	b.Write(prefix)
	b.WriteString(",\"rules\":[\n")
	for i := range g.Rules {
		line, err := marshal(g.Rules[i])
		if err != nil {
			return nil, err
		}
		b.Write(line)
		if i < len(g.Rules)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("]}\n")
	return b.Bytes(), nil
}

func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("encode json: %w", err)
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}
