package mcp

import (
	"reflect"
	"strings"
	"testing"
)

func TestLeaves(t *testing.T) {
	c := catalog(t)
	tests := []struct {
		name  string
		tool  string
		input map[string]any
		want  []Leaf
	}{
		{
			"path names of every spelling", "read_file",
			map[string]any{"file_path": "/a", "filePath": "/b", "dir": "/c"},
			[]Leaf{{KindPath, "dir", "/c"}, {KindPath, "filePath", "/b"}, {KindPath, "file_path", "/a"}},
		},
		{
			"command and url", "run_it",
			map[string]any{"command": "ls", "endpoint": "https://x.test/"},
			[]Leaf{{KindCommand, "command", "ls"}, {KindURL, "endpoint", "https://x.test/"}},
		},
		{
			"query is sql for a sql tool", "run_sql_query",
			map[string]any{"query": "select 1"},
			[]Leaf{{KindSQL, "query", "select 1"}},
		},
		{
			"query is text for a search tool", "search_issues",
			map[string]any{"query": "is:open"},
			[]Leaf{{KindText, "query", "is:open"}},
		},
		{
			"nested object and list take the key", "write_files",
			map[string]any{"opts": map[string]any{"path": []any{"/x", "/y"}}, "n": 3.0},
			[]Leaf{{KindPath, "path", "/x"}, {KindPath, "path", "/y"}},
		},
		{
			"other strings are text", "post_note",
			map[string]any{"body": "hello", "title": "t"},
			[]Leaf{{KindText, "body", "hello"}, {KindText, "title", "t"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := c.Leaves(tt.tool, tt.input)
			if !ok || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v ok=%v, want %+v", got, ok, tt.want)
			}
		})
	}
}

func TestLeavesLimits(t *testing.T) {
	c := catalog(t)
	many := make([]any, c.Fields.Limits.MaxLeaves+1)
	for i := range many {
		many[i] = "x"
	}
	if _, ok := c.Leaves("t", map[string]any{"a": many}); ok {
		t.Error("more leaves than max_leaves must not be complete")
	}
	if _, ok := c.Leaves("t", map[string]any{"a": many[:c.Fields.Limits.MaxLeaves]}); !ok {
		t.Error("exactly max_leaves must be complete")
	}
	var deep any = "x"
	for range c.Fields.Limits.MaxDepth + 2 {
		deep = []any{deep}
	}
	if _, ok := c.Leaves("t", map[string]any{"a": deep}); ok {
		t.Error("nesting over max_depth must not be complete")
	}
}

func TestFieldsDataRejectsDuplicates(t *testing.T) {
	f := FieldsData{
		Kinds:    map[string][]string{"path": {"x"}, "command": {"X"}, "sql": {"s"}, "url": {"u"}},
		SQLTools: []string{"sql"}, Limits: FieldLimits{MaxLeaves: 1, MaxDepth: 1},
	}
	if err := f.validate(); err == nil || !strings.Contains(err.Error(), "kinds") {
		t.Errorf("got %v", err)
	}
}

func FuzzLeaves(f *testing.F) {
	f.Add("get_x", "file_path", "/etc/passwd", 3)
	f.Add("", "", "", 0)
	f.Fuzz(func(t *testing.T, tool, key, val string, depth int) {
		c, err := DefaultCatalog()
		if err != nil {
			t.Fatal(err)
		}
		var v any = val
		for range depth % 100 {
			v = map[string]any{key: []any{v}}
		}
		leaves, _ := c.Leaves(tool, map[string]any{key: v})
		if len(leaves) > c.Fields.Limits.MaxLeaves {
			t.Fatalf("%d leaves", len(leaves))
		}
	})
}
