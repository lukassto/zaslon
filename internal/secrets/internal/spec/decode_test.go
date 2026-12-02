package spec

import (
	"strings"
	"testing"
	"testing/fstest"
)

type sample struct {
	A int    `yaml:"a" json:"a"`
	B string `yaml:"b" json:"b"`
}

func TestDecodeYAMLIsStrict(t *testing.T) {
	tests := []struct {
		name, in string
		ok       bool
	}{
		{"valid", "a: 1\nb: x\n", true},
		{"unknown key", "a: 1\nc: 2\n", false},
		{"two documents", "a: 1\n---\na: 2\n", false},
		{"empty", "", false},
		{"wrong type", "a: text\n", false},
	}
	for _, tc := range tests {
		_, err := DecodeYAML[sample]([]byte(tc.in))
		if (err == nil) != tc.ok {
			t.Errorf("%s: err = %v, want ok = %v", tc.name, err, tc.ok)
		}
	}
}

func TestDecodeJSONIsStrict(t *testing.T) {
	tests := []struct {
		name, in string
		ok       bool
	}{
		{"valid", `{"a":1,"b":"x"}`, true},
		{"unknown key", `{"a":1,"c":2}`, false},
		{"trailing data", `{"a":1} {"a":2}`, false},
		{"empty", ``, false},
	}
	for _, tc := range tests {
		_, err := DecodeJSON[sample]([]byte(tc.in))
		if (err == nil) != tc.ok {
			t.Errorf("%s: err = %v, want ok = %v", tc.name, err, tc.ok)
		}
	}
}

func TestReadNamesTheFileInErrors(t *testing.T) {
	fsys := fstest.MapFS{"bad.yml": {Data: []byte("zzz: 1")}, "bad.json": {Data: []byte("{")}}
	if _, err := ReadYAML[sample](fsys, "missing.yml"); err == nil || !strings.Contains(err.Error(), "missing.yml") {
		t.Errorf("missing file error = %v", err)
	}
	if _, err := ReadYAML[sample](fsys, "bad.yml"); err == nil || !strings.Contains(err.Error(), "bad.yml") {
		t.Errorf("bad yaml error = %v", err)
	}
	if _, err := ReadJSON[sample](fsys, "bad.json"); err == nil || !strings.Contains(err.Error(), "bad.json") {
		t.Errorf("bad json error = %v", err)
	}
}

func TestValidID(t *testing.T) {
	good := []string{"a", "aws-access-token", "1password-secret-key", "x2"}
	bad := []string{"", "-a", "a-", "a--b", "A", "a_b", "a b", "a]", strings.Repeat("a", 65)}
	for _, id := range good {
		if !ValidID(id) {
			t.Errorf("%q should be valid", id)
		}
	}
	for _, id := range bad {
		if ValidID(id) {
			t.Errorf("%q should be invalid", id)
		}
	}
}

func TestIDSetRejectsDuplicates(t *testing.T) {
	s := newIDSet("test")
	if err := s.add("a"); err != nil {
		t.Fatal(err)
	}
	if err := s.add("a"); err == nil {
		t.Fatal("duplicate accepted")
	}
	if err := s.add("A"); err == nil {
		t.Fatal("ill-formed id accepted")
	}
	if !s.has("a") || s.has("b") {
		t.Fatal("has is wrong")
	}
}
