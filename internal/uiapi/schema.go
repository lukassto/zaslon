package uiapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/lukassto/zaslon/ui"
)

const (
	schemaFile = "contract/api.v1.schema.json"
	routesFile = "contract/routes.json"
)

// Route is one entry of ui/contract/routes.json.
type Route struct {
	Method   string `json:"method"`
	Path     string `json:"path"`
	Request  string `json:"request"`
	Response string `json:"response"`
	Write    bool   `json:"write"`
	Presence bool   `json:"presence"`
	Summary  string `json:"summary"`
	// ContentType is set for a route whose answer is not JSON.
	ContentType string `json:"content_type"`
}

// Contract is the schema and the route table, loaded from the embedded files.
type Contract struct {
	defs   map[string]any
	Routes []Route
}

// LoadContract reads the embedded contract. It fails when a file is missing or
// does not parse, so a broken contract never starts a server.
func LoadContract() (*Contract, error) {
	raw, err := ui.Files.ReadFile(schemaFile)
	if err != nil {
		return nil, fmt.Errorf("uiapi: read schema: %w", err)
	}
	var doc struct {
		Defs map[string]any `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("uiapi: parse schema: %w", err)
	}
	rawRoutes, err := ui.Files.ReadFile(routesFile)
	if err != nil {
		return nil, fmt.Errorf("uiapi: read routes: %w", err)
	}
	var rt struct {
		Routes []Route `json:"routes"`
	}
	if err := json.Unmarshal(rawRoutes, &rt); err != nil {
		return nil, fmt.Errorf("uiapi: parse routes: %w", err)
	}
	return &Contract{defs: doc.Defs, Routes: rt.Routes}, nil
}

// Definitions returns the names of the schema definitions, sorted.
func (c *Contract) Definitions() []string {
	out := make([]string, 0, len(c.defs))
	for k := range c.defs {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Validate checks a JSON document against the definition name. It returns one
// line per problem, empty when the document conforms. It understands the
// keywords the contract uses: type (also a list), enum, const, oneOf, $ref,
// properties, required, additionalProperties, items, minimum and maximum.
func (c *Contract) Validate(name string, doc []byte) ([]string, error) {
	def, ok := c.defs[name]
	if !ok {
		return nil, fmt.Errorf("uiapi: no definition %q", name)
	}
	var v any
	if err := json.Unmarshal(doc, &v); err != nil {
		return nil, fmt.Errorf("uiapi: document is not JSON: %w", err)
	}
	return c.check(def, v, "$"), nil
}

func (c *Contract) check(schema, doc any, path string) []string {
	s, ok := schema.(map[string]any)
	if !ok {
		return []string{path + ": schema is not an object"}
	}
	if r, ok := s["$ref"].(string); ok {
		name, found := strings.CutPrefix(r, "#/$defs/")
		target, known := c.defs[name]
		if !found || !known {
			return []string{path + ": unknown reference " + r}
		}
		return c.check(target, doc, path)
	}
	if alts, ok := s["oneOf"].([]any); ok {
		return c.checkOneOf(alts, doc, path)
	}
	out := checkValue(s, doc, path)
	if t, ok := s["type"]; ok && !typeMatches(t, doc) {
		return append(out, fmt.Sprintf("%s: want type %v, got %s", path, t, kindOf(doc)))
	}
	out = append(out, checkNumber(s, doc, path)...)
	switch d := doc.(type) {
	case []any:
		out = append(out, c.checkItems(s, d, path)...)
	case map[string]any:
		out = append(out, c.checkObject(s, d, path)...)
	}
	return out
}

// checkValue checks const and enum.
func checkValue(s map[string]any, doc any, path string) []string {
	var out []string
	if cv, ok := s["const"]; ok && !jsonEqual(cv, doc) {
		out = append(out, fmt.Sprintf("%s: want %v, got %v", path, cv, doc))
	}
	if e, ok := s["enum"].([]any); ok && !slices.ContainsFunc(e, func(x any) bool { return jsonEqual(x, doc) }) {
		out = append(out, fmt.Sprintf("%s: %v is not one of %v", path, doc, e))
	}
	return out
}

func (c *Contract) checkItems(s map[string]any, d []any, path string) []string {
	items, ok := s["items"]
	if !ok {
		return nil
	}
	var out []string
	for i, it := range d {
		out = append(out, c.check(items, it, fmt.Sprintf("%s[%d]", path, i))...)
	}
	return out
}

func (c *Contract) checkOneOf(alts []any, doc any, path string) []string {
	matched := 0
	var first []string
	for _, a := range alts {
		if p := c.check(a, doc, path); len(p) == 0 {
			matched++
		} else if first == nil {
			first = p
		}
	}
	if matched == 1 {
		return nil
	}
	return []string{fmt.Sprintf("%s: matches %d of the alternatives (%v)", path, matched, first)}
}

func (c *Contract) checkObject(s, d map[string]any, path string) []string {
	out := missingMembers(s, d, path)
	props, _ := s["properties"].(map[string]any)
	keys := make([]string, 0, len(d))
	for k := range d {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, c.checkMember(s, props, k, d[k], path)...)
	}
	return out
}

func missingMembers(s, d map[string]any, path string) []string {
	req, _ := s["required"].([]any)
	var out []string
	for _, r := range req {
		name, _ := r.(string)
		if _, present := d[name]; name != "" && !present {
			out = append(out, path+": missing required member "+name)
		}
	}
	return out
}

func (c *Contract) checkMember(s, props map[string]any, key string, val any, path string) []string {
	if ps, known := props[key]; known {
		return c.check(ps, val, path+"."+key)
	}
	if s["additionalProperties"] == false {
		return []string{path + ": unknown member " + key}
	}
	if ap, ok := s["additionalProperties"].(map[string]any); ok {
		return c.check(ap, val, path+"."+key)
	}
	return nil
}

func checkNumber(s map[string]any, doc any, path string) []string {
	n, ok := doc.(float64)
	if !ok {
		return nil
	}
	var out []string
	if m, ok := s["minimum"].(float64); ok && n < m {
		out = append(out, fmt.Sprintf("%s: %v is below %v", path, n, m))
	}
	if m, ok := s["maximum"].(float64); ok && n > m {
		out = append(out, fmt.Sprintf("%s: %v is above %v", path, n, m))
	}
	return out
}

func typeMatches(t, doc any) bool {
	switch tv := t.(type) {
	case string:
		return kindMatches(tv, doc)
	case []any:
		return slices.ContainsFunc(tv, func(x any) bool { s, _ := x.(string); return kindMatches(s, doc) })
	}
	return false
}

func kindMatches(want string, doc any) bool {
	switch want {
	case "string":
		_, ok := doc.(string)
		return ok
	case "boolean":
		_, ok := doc.(bool)
		return ok
	case "number":
		_, ok := doc.(float64)
		return ok
	case "integer":
		n, ok := doc.(float64)
		return ok && n == math.Trunc(n)
	case "null":
		return doc == nil
	case "array":
		_, ok := doc.([]any)
		return ok
	case "object":
		_, ok := doc.(map[string]any)
		return ok
	}
	return false
}

func kindOf(doc any) string {
	switch doc.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case bool:
		return "boolean"
	case float64:
		return "number"
	case []any:
		return "array"
	}
	return "object"
}

func jsonEqual(a, b any) bool {
	x, ea := json.Marshal(a)
	y, eb := json.Marshal(b)
	return errors.Join(ea, eb) == nil && string(x) == string(y)
}

// RouteFor returns the route with the method and path pattern, ignoring the
// query part of the pattern.
func (c *Contract) RouteFor(method, pattern string) (Route, bool) {
	for _, r := range c.Routes {
		p, _, _ := strings.Cut(r.Path, "?")
		if r.Method == method && p == pattern {
			return r, true
		}
	}
	return Route{}, false
}
