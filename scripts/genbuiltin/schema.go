package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/learn"
	"github.com/lukassto/zaslon/internal/policy"
)

const schemaDir = "docs/reference/schema/"

// schemaSpec names one schema file and the Go type it describes.
type schemaSpec struct {
	file, title string
	typ         reflect.Type
}

func schemaSpecs() []schemaSpec {
	return []schemaSpec{
		{"policy-pack.schema.json", "Zaslon rule pack", reflect.TypeFor[policy.PackFile]()},
		{"policy-file.schema.json", "Zaslon user, project or managed policy file", reflect.TypeFor[policy.File]()},
		{"engine-config.schema.json", "Zaslon policy engine defaults and overlay", reflect.TypeFor[policy.Config]()},
		{"config.schema.json", "Zaslon config.yml", reflect.TypeFor[config.Config]()},
		{"learn-output.schema.json", "Output of zaslon learn --format json", reflect.TypeFor[learn.Document]()},
	}
}

// enums lists the closed value sets by "Type.Field", taken from the code that
// accepts them, so a schema never disagrees with the loader.
func enums() map[string][]string {
	reg := policy.DefaultRegistry()
	kinds := make([]string, 0, len(reg))
	for k := range reg {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	return map[string][]string{
		"RuleSpec.Verdict": {string(policy.Allow), string(policy.Ask), string(policy.Deny)},
		"RuleSpec.Kind":    kinds,
		"RuleSpec.Access":  {"read", "write", "any"},
		"Config.Mode":      {"enforce", "monitor"},
		"Config.Preset":    {"strict", "balanced", "guardrails"},
	}
}

// required lists the keys a type must carry. A rule needs examples: the loader
// rejects one without a match and a not_match example, and the schema says so
// before the file is ever loaded.
func required() map[string][]string {
	return map[string][]string{
		"RuleSpec": {"id", "examples"},
		"Examples": {"match", "not_match"},
		"PackFile": {"version", "pack", "rules"},
		"File":     {"version"},
	}
}

// renderSchemas returns the schema files by repository path.
func renderSchemas(out map[string][]byte) error {
	for _, s := range schemaSpecs() {
		g := schemaGen{enums: enums(), required: required()}
		doc := g.object(s.typ)
		doc["$schema"] = "https://json-schema.org/draft/2020-12/schema"
		doc["title"] = s.title
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(doc); err != nil {
			return fmt.Errorf("genbuiltin: encode %s: %w", s.file, err)
		}
		if g.err != nil {
			return g.err
		}
		out[schemaDir+s.file] = b.Bytes()
	}
	return nil
}

type schemaGen struct {
	enums    map[string][]string
	required map[string][]string
	err      error
}

func (g *schemaGen) object(t reflect.Type) map[string]any {
	props := map[string]any{}
	need := append([]string(nil), g.required[t.Name()]...)
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name := fieldName(f)
		if name == "" || name == "-" {
			continue
		}
		node := g.node(f.Type)
		flags := strings.Split(f.Tag.Get("schema"), ",")
		if slices.Contains(flags, "nullable") {
			node = map[string]any{"anyOf": []any{node, map[string]any{"type": "null"}}}
		}
		if slices.Contains(flags, "required") {
			need = append(need, name)
		}
		if e, ok := g.enums[t.Name()+"."+f.Name]; ok {
			node["enum"] = e
		}
		props[name] = node
	}
	o := map[string]any{"type": "object", "additionalProperties": false, "properties": props}
	if len(need) > 0 {
		o["required"] = need
	}
	return o
}

// fieldName is the key of a field in the file the schema describes: its yaml
// name, or its json name for the types of JSON documents.
func fieldName(f reflect.StructField) string {
	for _, tag := range []string{"yaml", "json"} {
		if name, _, _ := strings.Cut(f.Tag.Get(tag), ","); name != "" {
			return name
		}
	}
	return ""
}

func (g *schemaGen) node(t reflect.Type) map[string]any {
	switch t.Kind() { //nolint:exhaustive // the default rejects every kind the data does not use.
	case reflect.String:
		if t.Name() == "CondValue" {
			return map[string]any{"type": []string{"string", "boolean", "integer"}}
		}
		return map[string]any{"type": "string"}
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int:
		return map[string]any{"type": "integer"}
	case reflect.Pointer:
		return g.node(t.Elem())
	case reflect.Slice:
		return map[string]any{"type": "array", "items": g.node(t.Elem())}
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": g.node(t.Elem())}
	case reflect.Struct:
		return g.object(t)
	default:
		g.err = fmt.Errorf("genbuiltin: no schema for kind %s of %s", t.Kind(), t)
		return map[string]any{}
	}
}
