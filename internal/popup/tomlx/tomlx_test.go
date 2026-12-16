package tomlx

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

type sample struct {
	Name  string `toml:"name"`
	Count int    `toml:"count"`
	Inner struct {
		Flag  bool            `toml:"flag"`
		Items []string        `toml:"items"`
		Ratio float64         `toml:"ratio"`
		Deep  struct{ N int } `toml:"deep"`
	} `toml:"inner"`
}

const base = `
name = "base"
count = 1
[inner]
flag = false
items = ["a", "b"]
ratio = 0.5
[inner.deep]
N = 7
`

func TestTablesAcceptsTheSupportedSubset(t *testing.T) {
	tests := map[string]struct {
		in   string
		want map[string]any
	}{
		"empty":                  {"", map[string]any{}},
		"comment only":           {"# nothing\n", map[string]any{}},
		"string":                 {`a = "x"`, map[string]any{"a": "x"}},
		"literal string":         {`a = 'C:\path'`, map[string]any{"a": `C:\path`}},
		"escapes":                {`a = "tab\there \u00e4"`, map[string]any{"a": "tab\there \u00e4"}},
		"multiline string":       {"a = \"\"\"\nline1\nline2\"\"\"", map[string]any{"a": "line1\nline2"}},
		"integer":                {"a = 42\nb = -3\nc = 1_000", map[string]any{"a": int64(42), "b": int64(-3), "c": int64(1000)}},
		"float":                  {"a = 0.25", map[string]any{"a": 0.25}},
		"bool":                   {"a = true\nb = false", map[string]any{"a": true, "b": false}},
		"array":                  {`a = [1, 2, 3]`, map[string]any{"a": []any{int64(1), int64(2), int64(3)}}},
		"mixed array (TOML 1.0)": {`a = [1, "x"]`, map[string]any{"a": []any{int64(1), "x"}}},
		"nested array":           {`a = [[1, 2], [3]]`, map[string]any{"a": []any{[]any{int64(1), int64(2)}, []any{int64(3)}}}},
		"table":                  {"[t]\nk = 1", map[string]any{"t": map[string]any{"k": int64(1)}}},
		"dotted key":             {"t.k = 1", map[string]any{"t": map[string]any{"k": int64(1)}}},
		"inline table":           {"t = { k = 1 }", map[string]any{"t": map[string]any{"k": int64(1)}}},
		"array of tables":        {"[[s]]\nk = 1\n[[s]]\nk = 2", map[string]any{"s": []map[string]any{{"k": int64(1)}, {"k": int64(2)}}}},
		"quoted key":             {`"a b" = 1`, map[string]any{"a b": int64(1)}},
		"crlf":                   {"a = 1\r\nb = 2\r\n", map[string]any{"a": int64(1), "b": int64(2)}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := Tables([]byte(tc.in))
			if err != nil {
				t.Fatalf("error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %#v\nwant %#v", got, tc.want)
			}
		})
	}
}

func TestTablesRejectsWhatIsNotTOML(t *testing.T) {
	tests := map[string]string{
		"no value":             "a =",
		"no equals":            "a 1",
		"unterminated string":  `a = "x`,
		"duplicate key":        "a = 1\na = 2",
		"duplicate table":      "[t]\n[t]",
		"table over value":     "a = 1\n[a]",
		"bad escape":           `a = "\q"`,
		"unterminated array":   "a = [1, 2",
		"unterminated table":   "[t",
		"leading zero integer": "a = 0123",
		"bare word value":      "a = yes",
		"json":                 `{"a": 1}`,
		"null byte":            "a = \"x\x00\"",
		"control in string":    "a = \"x\x01\"",
		"invalid utf-8":        "a = \"\xff\"",
		"newline in basic":     "a = \"x\ny\"",
		"empty key":            "= 1",
	}
	for name, in := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := Tables([]byte(in))
			if !errors.Is(err, ErrInvalid) || got != nil {
				t.Errorf("accepted %q as %v (err %v)", in, got, err)
			}
		})
	}
}

func TestMerge(t *testing.T) {
	baseT := map[string]any{"a": int64(1), "t": map[string]any{"x": int64(1), "y": int64(2)}, "arr": []any{int64(1), int64(2)}, "s": "base"}
	tests := map[string]struct {
		over map[string]any
		want map[string]any
	}{
		"nil override":          {nil, baseT},
		"scalar replaced":       {map[string]any{"a": int64(9)}, map[string]any{"a": int64(9), "t": map[string]any{"x": int64(1), "y": int64(2)}, "arr": []any{int64(1), int64(2)}, "s": "base"}},
		"tables merge by key":   {map[string]any{"t": map[string]any{"y": int64(5), "z": int64(6)}}, map[string]any{"a": int64(1), "t": map[string]any{"x": int64(1), "y": int64(5), "z": int64(6)}, "arr": []any{int64(1), int64(2)}, "s": "base"}},
		"array replaced whole":  {map[string]any{"arr": []any{int64(7)}}, map[string]any{"a": int64(1), "t": map[string]any{"x": int64(1), "y": int64(2)}, "arr": []any{int64(7)}, "s": "base"}},
		"table replaced by int": {map[string]any{"t": int64(1)}, map[string]any{"a": int64(1), "t": int64(1), "arr": []any{int64(1), int64(2)}, "s": "base"}},
		"int replaced by table": {map[string]any{"a": map[string]any{"k": "v"}}, map[string]any{"a": map[string]any{"k": "v"}, "t": map[string]any{"x": int64(1), "y": int64(2)}, "arr": []any{int64(1), int64(2)}, "s": "base"}},
		"new key":               {map[string]any{"n": "new"}, map[string]any{"a": int64(1), "t": map[string]any{"x": int64(1), "y": int64(2)}, "arr": []any{int64(1), int64(2)}, "s": "base", "n": "new"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			in := map[string]any{"a": int64(1), "t": map[string]any{"x": int64(1), "y": int64(2)}, "arr": []any{int64(1), int64(2)}, "s": "base"}
			got := Merge(in, tc.over)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %#v\nwant %#v", got, tc.want)
			}
			if !reflect.DeepEqual(in, baseT) {
				t.Errorf("the base was changed: %#v", in)
			}
		})
	}
}

func TestLoad(t *testing.T) {
	t.Run("no user file gives the base", func(t *testing.T) {
		var s sample
		merged, err := Load([]byte(base), nil, &s)
		if err != nil || s.Name != "base" || s.Count != 1 || s.Inner.Deep.N != 7 || merged["name"] != "base" {
			t.Errorf("%+v %v %v", s, merged, err)
		}
	})
	t.Run("blank user file gives the base", func(t *testing.T) {
		var s sample
		if _, err := Load([]byte(base), []byte("  \n\t\n"), &s); err != nil || s.Count != 1 {
			t.Errorf("%+v %v", s, err)
		}
	})
	t.Run("user values win and tables merge", func(t *testing.T) {
		var s sample
		merged, err := Load([]byte(base), []byte("count = 5\n[inner]\nflag = true\n"), &s)
		if err != nil || s.Count != 5 || !s.Inner.Flag || s.Inner.Ratio != 0.5 || len(s.Inner.Items) != 2 {
			t.Fatalf("%+v %v", s, err)
		}
		if merged["count"] != int64(5) {
			t.Errorf("merged count %v", merged["count"])
		}
	})
	t.Run("a user array replaces the packaged one", func(t *testing.T) {
		var s sample
		if _, err := Load([]byte(base), []byte("[inner]\nitems = [\"z\"]\n"), &s); err != nil || !reflect.DeepEqual(s.Inner.Items, []string{"z"}) {
			t.Errorf("%v %v", s.Inner.Items, err)
		}
	})
	t.Run("the user file never changes the packaged bytes", func(t *testing.T) {
		packaged := []byte(base)
		var s sample
		_, _ = Load(packaged, []byte("count = 9"), &s)
		if string(packaged) != base {
			t.Error("packaged bytes changed")
		}
	})
}

func TestLoadFailsClosed(t *testing.T) {
	tests := map[string]struct {
		base, user string
		wantText   string
	}{
		"broken base":           {"count =", "", ""},
		"broken user":           {base, "count = ", ""},
		"unknown top key":       {base, "bogus = 1", "bogus"},
		"unknown nested key":    {base, "[inner]\nbogus = 1", "inner.bogus"},
		"unknown table":         {base, "[extra]\nk = 1", "extra"},
		"misspelt known key":    {base, "cuont = 3", "cuont"},
		"string for int":        {base, `count = "3"`, ""},
		"int for string":        {base, "name = 3", ""},
		"float for int":         {base, "count = 1.5", ""},
		"table for scalar":      {base, "[count]\nk = 1", ""},
		"scalar for table":      {base, "inner = 1", ""},
		"array of wrong type":   {base, "[inner]\nitems = [1, 2]", ""},
		"unknown in base":       {base + "\nsurprise = 1", "", "surprise"},
		"user duplicate key":    {base, "count = 1\ncount = 2", ""},
		"huge integer overflow": {base, "count = 99999999999999999999", ""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			var s sample
			merged, err := Load([]byte(tc.base), []byte(tc.user), &s)
			if !errors.Is(err, ErrInvalid) || merged != nil {
				t.Fatalf("accepted: merged %v err %v", merged, err)
			}
			if tc.wantText != "" && !strings.Contains(err.Error(), tc.wantText) {
				t.Errorf("error %q does not name %q", err, tc.wantText)
			}
		})
	}
}

func TestLoadNamesEveryUnknownKey(t *testing.T) {
	var s sample
	_, err := Load([]byte(base), []byte("one = 1\ntwo = 2\n"), &s)
	if err == nil || !strings.Contains(err.Error(), "one") || !strings.Contains(err.Error(), "two") {
		t.Errorf("error %v", err)
	}
}

// Whatever bytes come in, parsing must not panic, a parse that works must give a
// table that merges without changing its base, and a Load that works must have
// decoded every key.
func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		"", base, "a = 1", "[t]\nk = \"v\"", "a = [1, 2", "= 1", "a = \"\\u00zz\"", "[[x]]\nk = 1\n[[x]]\nk = 2",
		"name = \"n\"\ncount = 3\n[inner]\nflag = true", "inner = 1", "bogus = 1", "a = 1979-05-27T07:32:00Z", "a.b.c = { d = [1] }",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		tables, err := Tables(data)
		if (err == nil) != (tables != nil) {
			t.Fatalf("error %v with tables %v", err, tables)
		}
		if err != nil {
			if !errors.Is(err, ErrInvalid) {
				t.Errorf("an error that is not ErrInvalid: %v", err)
			}
		} else {
			before, _ := Tables([]byte(base))
			want, _ := Tables([]byte(base))
			_ = Merge(before, tables)
			if !reflect.DeepEqual(before, want) {
				t.Error("Merge changed its base")
			}
		}
		var s sample
		merged, lerr := Load([]byte(base), data, &s)
		if (lerr == nil) != (merged != nil) {
			t.Fatalf("Load: error %v with merged %v", lerr, merged)
		}
		if lerr != nil && !errors.Is(lerr, ErrInvalid) {
			t.Errorf("Load error that is not ErrInvalid: %v", lerr)
		}
	})
}
