package mcp

import (
	_ "embed" // the field table is part of the binary, so a missing file can never mean "no checks".
	"errors"
	"fmt"
	"sort"
	"strings"
)

//go:embed data/fields.yml
var fieldsYAML []byte

// Kind says what a string of a tool input holds, judged from the field name.
type Kind string

// Kinds of input strings.
const (
	KindPath    Kind = "path"
	KindCommand Kind = "command"
	KindSQL     Kind = "sql"
	KindURL     Kind = "url"
	KindText    Kind = "text"
)

// FieldsData is the table of input field names by kind.
type FieldsData struct {
	Kinds    map[string][]string `yaml:"kinds"`
	SQLTools []string            `yaml:"sql_tools"`
	Limits   FieldLimits         `yaml:"limits"`

	names map[string]Kind
}

// FieldLimits bound the walk over a tool input.
type FieldLimits struct {
	MaxLeaves int `yaml:"max_leaves"`
	MaxDepth  int `yaml:"max_depth"`
}

// Leaf is one string of a tool input and the kind its field name gives it.
type Leaf struct {
	Kind  Kind
	Field string
	Value string
}

func (f *FieldsData) validate() error {
	f.names = map[string]Kind{}
	for _, k := range []Kind{KindPath, KindCommand, KindSQL, KindURL} {
		if len(f.Kinds[string(k)]) == 0 {
			return fmt.Errorf("kind %s has no field names", k)
		}
		for _, n := range f.Kinds[string(k)] {
			key := fieldKey(n)
			if prev, dup := f.names[key]; dup {
				return fmt.Errorf("field %q is of kinds %s and %s", n, prev, k)
			}
			f.names[key] = k
		}
	}
	if len(f.Kinds) != 4 {
		return errors.New("fields: unknown kind")
	}
	if len(f.SQLTools) == 0 || f.Limits.MaxLeaves <= 0 || f.Limits.MaxDepth <= 0 {
		return errors.New("fields: sql_tools and limits must be set")
	}
	return nil
}

// fieldKey folds a field name: lower case without separators.
func fieldKey(name string) string {
	return strings.ToLower(strings.NewReplacer("_", "", "-", "", ".", "", " ", "").Replace(name))
}

// Leaves lists the string leaves of a tool input with their kinds, in a fixed
// order. ok is false when the input has more string leaves or more nesting
// than the limits allow: the caller must not treat the leaves as complete.
// A leaf takes the name of the nearest enclosing object key, so a list under
// "path" is a list of paths.
func (c *Catalog) Leaves(tool string, input map[string]any) (leaves []Leaf, ok bool) {
	w := walker{c: c, sql: c.sqlTool(tool)}
	ok = w.walk(input, "", 0)
	return w.leaves, ok
}

type walker struct {
	c      *Catalog
	sql    bool
	leaves []Leaf
}

func (w *walker) walk(v any, field string, depth int) bool {
	if depth > w.c.Fields.Limits.MaxDepth {
		return false
	}
	switch t := v.(type) {
	case string:
		if len(w.leaves) >= w.c.Fields.Limits.MaxLeaves {
			return false
		}
		w.leaves = append(w.leaves, Leaf{Kind: w.kindOf(field), Field: field, Value: t})
	case []any:
		return w.walkList(t, field, depth)
	case map[string]any:
		return w.walkObject(t, depth)
	}
	return true
}

func (w *walker) walkList(list []any, field string, depth int) bool {
	for _, item := range list {
		if !w.walk(item, field, depth+1) {
			return false
		}
	}
	return true
}

// walkObject visits the keys in sorted order, so one input gives one answer.
func (w *walker) walkObject(obj map[string]any, depth int) bool {
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !w.walk(obj[k], k, depth+1) {
			return false
		}
	}
	return true
}

// kindOf gives a field its kind. A sql field is a statement only for a tool
// that runs SQL, because "query" is also the search text of every other tool.
func (w *walker) kindOf(field string) Kind {
	k, ok := w.c.Fields.names[fieldKey(field)]
	switch {
	case !ok:
		return KindText
	case k == KindSQL && !w.sql:
		return KindText
	}
	return k
}

// sqlTool reports whether a word of the tool name is one of sql_tools.
func (c *Catalog) sqlTool(tool string) bool {
	for _, w := range words(tool) {
		if contains(c.Fields.SQLTools, w) {
			return true
		}
	}
	return false
}
