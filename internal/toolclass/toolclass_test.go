package toolclass

import (
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"
)

func mustConfig(tb testing.TB) Config {
	tb.Helper()
	c, err := DefaultConfig()
	if err != nil {
		tb.Fatal(err)
	}
	return c
}

func TestInfer(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		class      string
		reason     string
		wantTarget string
	}{
		{"command", `{"command":"ls"}`, "cmd", "", "ls"},
		{"cmd", `{"cmd":"ls"}`, "cmd", "", "ls"},
		{"command with a description and flags", `{"command":"ls","description":"list","timeout":5,"background":true}`, "cmd", "", "ls"},
		{"file path", `{"file_path":"/a/b"}`, "path", "", "/a/b"},
		{"path", `{"path":"a"}`, "path", "", "a"},
		{"url", `{"url":"https://example.com"}`, "url", "", "https://example.com"},
		{"no input", `{}`, "none", "", ""},
		{"flags and numbers only", `{"all":true,"limit":3,"x":null}`, "none", "", ""},
		{"command and path", `{"command":"ls","path":"/"}`, "", ReasonMixed, ""},
		{"command and cmd", `{"command":"ls","cmd":"ls"}`, "", ReasonMixed, ""},
		{"empty command", `{"command":""}`, "", ReasonBad, ""},
		{"command is a list", `{"command":["ls"]}`, "", ReasonBad, ""},
		{"command is a number", `{"command":1}`, "", ReasonBad, ""},
		{"an unknown string field", `{"query":"drop table"}`, "", ReasonUnknown, ""},
		{"an unknown string field next to a command", `{"command":"ls","env":"X=1"}`, "", ReasonUnknown, ""},
		{"a nested field", `{"options":{"command":"ls"}}`, "", ReasonUnknown, ""},
		{"a list field", `{"args":[]}`, "", ReasonUnknown, ""},
		{"a describing field that is not a string", `{"description":{"a":1}}`, "", ReasonUnknown, ""},
	}
	c := mustConfig(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var in map[string]any
			if err := json.Unmarshal([]byte(tt.input), &in); err != nil {
				t.Fatal(err)
			}
			got := c.Infer(in)
			if got.Class != tt.class || got.Reason != tt.reason || got.Target != tt.wantTarget {
				t.Errorf("Infer = %+v, want class %q reason %q target %q", got, tt.class, tt.reason, tt.wantTarget)
			}
		})
	}
}

// A tool that sends a command only sometimes has two shapes, which is what
// lets the learn step hold it back.
func TestInferShapeOfAToolThatSendsCommandSometimes(t *testing.T) {
	c := mustConfig(t)
	a := c.Infer(map[string]any{"command": "ls"}).Shape("Runner")
	b := c.Infer(map[string]any{}).Shape("Runner")
	other := c.Infer(map[string]any{"q": "x"}).Shape("Runner")
	if a != "Runner cmd" || b != "Runner none" || other != "Runner other" {
		t.Errorf("shapes = %q %q %q", a, b, other)
	}
}

func FuzzInfer(f *testing.F) {
	f.Add(`{"command":"ls"}`)
	f.Add(`{"command":"ls","path":1}`)
	f.Add(`{"a":{"b":[1,2]}}`)
	c, err := DefaultConfig()
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, doc string) {
		var in map[string]any
		if json.Unmarshal([]byte(doc), &in) != nil {
			return
		}
		got := c.Infer(in)
		if (got.Class == "") == (got.Reason == "") {
			t.Fatalf("exactly one of class and reason must be set: %+v", got)
		}
		if _, ok := c.Classes[got.Class]; got.Class != "" && !ok {
			t.Fatalf("class %q is not configured", got.Class)
		}
	})
}

func TestConfigValidate(t *testing.T) {
	good := string(configYAML)
	tests := []struct {
		name, yaml string
	}{
		{"unknown key", good + "\nextra: 1\n"},
		{"no none class", strings.Replace(good, "  none:", "  nothing:", 1)},
		{"a field in two classes", strings.Replace(good, "fields: [url]", "fields: [url, command]", 1)},
		{"file name with a slash", strings.Replace(good, "tool-classes.json", "a/b.json", 1)},
		{"fields without a target", strings.Replace(good, "target: url", "target: \"\"", 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := ParseConfig([]byte(tt.yaml)); err == nil {
				t.Error("want an error")
			}
		})
	}
	if _, err := ParseConfig([]byte(good)); err != nil {
		t.Fatal(err)
	}
}

type memFS struct{ files map[string][]byte }

func (m *memFS) ReadFile(name string) ([]byte, error) {
	d, ok := m.files[name]
	if !ok {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	return d, nil
}

func (m *memFS) WriteFile(name string, data []byte, _ fs.FileMode) error {
	m.files[name] = data
	return nil
}

var t0 = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func TestStore(t *testing.T) {
	mem := &memFS{files: map[string][]byte{}}
	s := Open(mem, "/s/tool-classes.json", mustConfig(t))
	if _, ok, err := s.Lookup("Runner"); ok || err != nil {
		t.Fatalf("an empty store has nothing: %v %v", ok, err)
	}
	e, err := s.Add("Runner", "cmd", "abcd1234", &Evidence{Runs: 3, Days: 2}, t0)
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.Lookup("Runner")
	if err != nil || !ok || got.ID != e.ID || got.Class != "cmd" {
		t.Fatalf("Lookup = %+v %v %v", got, ok, err)
	}
	if !strings.Contains(string(mem.files["/s/tool-classes.json"]), `"v": 1`) {
		t.Errorf("the file has no version: %s", mem.files["/s/tool-classes.json"])
	}
	// A new classification of the same tool replaces the old one.
	if _, err := s.Add("Runner", "none", "", nil, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	list, _ := s.List()
	if len(list) != 1 || list[0].Class != "none" {
		t.Errorf("list = %+v", list)
	}
	if err := s.Revoke("nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Revoke(unknown) = %v", err)
	}
	if err := s.Revoke(list[0].ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.List(); len(list) != 0 {
		t.Errorf("list after revoke = %+v", list)
	}
}

func TestStoreRefusals(t *testing.T) {
	mem := &memFS{files: map[string][]byte{}}
	cfg := mustConfig(t)
	s := Open(mem, "/s/f.json", cfg)
	if _, err := s.Add("Runner", "wizard", "", nil, t0); err == nil {
		t.Error("an unknown class was accepted")
	}
	if _, err := s.Add("", "cmd", "", nil, t0); err == nil {
		t.Error("an empty tool was accepted")
	}
	cfg.MaxEntries = 1
	s = Open(mem, "/s/f.json", cfg)
	if _, err := s.Add("A", "cmd", "", nil, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add("B", "cmd", "", nil, t0); err == nil {
		t.Error("the limit was not enforced")
	}
}

// A file that cannot be trusted is no classification, and no write goes over it.
func TestStoreCorruptAndNewerFilesAreNotRead(t *testing.T) {
	for name, content := range map[string]string{
		"not json":     "{",
		"no version":   `{"classes":[{"id":"a","tool":"Runner","class":"cmd"}]}`,
		"newer format": `{"v":2,"classes":[{"id":"a","tool":"Runner","class":"cmd"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			mem := &memFS{files: map[string][]byte{"/s/f.json": []byte(content)}}
			s := Open(mem, "/s/f.json", mustConfig(t))
			if _, ok, err := s.Lookup("Runner"); ok || !errors.Is(err, ErrCorrupt) {
				t.Errorf("Lookup = %v %v, want ErrCorrupt", ok, err)
			}
			if _, err := s.Add("Runner", "cmd", "", nil, t0); !errors.Is(err, ErrCorrupt) {
				t.Errorf("Add over the file = %v", err)
			}
			if string(mem.files["/s/f.json"]) != content {
				t.Error("the file was overwritten")
			}
		})
	}
}
