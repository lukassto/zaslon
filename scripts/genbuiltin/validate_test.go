package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"
)

// check is a small validator for the subset of JSON Schema that the generated
// schemas use: type, properties, additionalProperties, required, items, enum.
// It returns the problems with a path to each.
func check(schema, doc any, path string) []string {
	s, _ := schema.(map[string]any)
	var out []string
	if e, ok := s["enum"].([]any); ok && !slices.Contains(e, doc) {
		out = append(out, fmt.Sprintf("%s: %v is not one of %v", path, doc, e))
	}
	switch s["type"] {
	case "string":
		if _, ok := doc.(string); !ok {
			out = append(out, fmt.Sprintf("%s: want a string, got %T", path, doc))
		}
	case "integer":
		if _, ok := doc.(int); !ok {
			out = append(out, fmt.Sprintf("%s: want an integer, got %T", path, doc))
		}
	case "boolean":
		if _, ok := doc.(bool); !ok {
			out = append(out, fmt.Sprintf("%s: want a boolean, got %T", path, doc))
		}
	case "array":
		list, ok := doc.([]any)
		if !ok {
			return append(out, fmt.Sprintf("%s: want a list, got %T", path, doc))
		}
		for i, it := range list {
			out = append(out, check(s["items"], it, fmt.Sprintf("%s[%d]", path, i))...)
		}
	case "object":
		out = append(out, checkObject(s, doc, path)...)
	}
	return out
}

func checkObject(s map[string]any, doc any, path string) []string {
	m, ok := doc.(map[string]any)
	if !ok {
		return []string{fmt.Sprintf("%s: want a mapping, got %T", path, doc)}
	}
	var out []string
	props, _ := s["properties"].(map[string]any)
	if req, ok := s["required"].([]any); ok {
		for _, r := range req {
			if _, found := m[r.(string)]; !found {
				out = append(out, fmt.Sprintf("%s: missing required key %s", path, r))
			}
		}
	}
	for k, v := range m {
		switch {
		case props[k] != nil:
			out = append(out, check(props[k], v, path+"."+k)...)
		case s["additionalProperties"] == false:
			out = append(out, fmt.Sprintf("%s: unknown key %s", path, k))
		case s["additionalProperties"] != nil:
			out = append(out, check(s["additionalProperties"], v, path+"."+k)...)
		}
	}
	return out
}

func loadSchema(t *testing.T, name string) any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", schemaDir, name))
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func loadYAML(t *testing.T, path string) any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", path))
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := yaml.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func glob(t *testing.T, pattern string) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join("..", "..", pattern))
	if err != nil || len(m) == 0 {
		t.Fatalf("no files for %s: %v", pattern, err)
	}
	return m
}

// TestShippedFilesMatchTheSchemas validates every built-in pack, the engine
// defaults, the config defaults and the presets, so the schemas stay usable
// for editor support and cannot drift from the files they describe.
func TestShippedFilesMatchTheSchemas(t *testing.T) {
	cases := []struct {
		schema string
		files  []string
	}{
		{"policy-pack.schema.json", glob(t, "internal/policy/packs/*.yaml")},
		{"engine-config.schema.json", append(glob(t, "internal/policy/data/defaults.yaml"), glob(t, "internal/config/presets/*.yml")...)},
		{"config.schema.json", glob(t, "internal/config/defaults.yml")},
	}
	for _, c := range cases {
		sch := loadSchema(t, c.schema)
		for _, f := range c.files {
			rel, _ := filepath.Rel(filepath.Join("..", ".."), f)
			doc := loadYAML(t, rel)
			if doc == nil { // an empty preset changes nothing.
				continue
			}
			if problems := check(sch, doc, filepath.Base(f)); len(problems) > 0 {
				t.Errorf("%s does not match %s:\n%v", rel, c.schema, problems)
			}
		}
	}
}

func TestSchemaRejectsTheKnownPitfalls(t *testing.T) {
	file := loadSchema(t, "policy-file.schema.json")
	parse := func(src string) any {
		var v any
		if err := yaml.Unmarshal([]byte(src), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	tests := []struct {
		name, src string
	}{
		{"null entry in a list", "version: 1\nrules:\n  - id: user.a\n    commands: [rm, ~]\n    examples: {match: [rm x], not_match: [ls]}\n"},
		{"null spelled out", "version: 1\nrules:\n  - id: user.a\n    commands: [rm, null]\n    examples: {match: [rm x], not_match: [ls]}\n"},
		{"rule without examples", "version: 1\nrules:\n  - id: user.a\n    commands: [rm]\n"},
		{"rule without a not_match example", "version: 1\nrules:\n  - id: user.a\n    examples: {match: [rm x]}\n"},
		{"unknown key", "version: 1\nrules:\n  - id: user.a\n    comands: [rm]\n    examples: {match: [rm x], not_match: [ls]}\n"},
		{"unknown verdict", "version: 1\nrules:\n  - id: user.a\n    verdict: block\n    examples: {match: [rm x], not_match: [ls]}\n"},
	}
	for _, tc := range tests {
		if problems := check(file, parse(tc.src), "policy"); len(problems) == 0 {
			t.Errorf("%s: the policy file schema accepted it", tc.name)
		}
	}
	good := "version: 1\nrules:\n  - id: user.a\n    commands: [rm]\n    verdict: ask\n    examples: {match: [rm x], not_match: [ls]}\n"
	if problems := check(file, parse(good), "policy"); len(problems) > 0 {
		t.Errorf("a good file was rejected: %v", problems)
	}
}
