package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

const sampleTOML = `
[allowlist]
regexes = ['''^true$''', '''abcdefghijklmnopqrstuvwxyz1234''']
stopwords = ["Example"]

[[rules]]
id = "demo-token"
description = "A demo token."
regex = '''\bdemo_[a-z0-9]{20}\b'''
keywords = ["Demo_"]
entropy = 3.5
secretGroup = 0

[[rules.allowlists]]
regexes = ['''^demo_x+$''']
stopwords = ["Sample"]

[[rules.allowlists]]
paths = ['''docs/.*''']

[[rules]]
id = "generic-api-key"
description = "Excluded by policy."
regex = '''.*'''

[[rules]]
id = "scoped"
description = "Has a path."
regex = '''x'''
path = '''.*\.tf'''

[[rules]]
id = "name-only"
description = "No regex."
path = '''.*\.p12'''

[[rules]]
id = "bad-re2"
description = "Lookahead is not RE2."
regex = '''(?=x)y'''
`

func TestBuildConvertsAndExcludes(t *testing.T) {
	out, err := Build([]byte(sampleTOML), "v1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	g, err := spec.DecodeJSON[spec.GenRules](out)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(sampleTOML))
	if g.Source != "gitleaks v1.2.3" || g.InputSHA256 != hex.EncodeToString(sum[:]) {
		t.Errorf("header = %q %q", g.Source, g.InputSHA256)
	}
	if len(g.Rules) != 1 || g.Rules[0].ID != "demo-token" || g.Rules[0].Keywords[0] != "demo_" {
		t.Fatalf("rules = %+v", g.Rules)
	}
	if len(g.Rules[0].Allow) != 1 || g.Rules[0].Allow[0].Stopwords[0] != "sample" {
		t.Errorf("the path-only allowlist must be dropped: %+v", g.Rules[0].Allow)
	}
	reasons := map[string]string{}
	for _, e := range g.Excluded {
		reasons[e.ID] = e.Reason
	}
	for _, id := range []string{"generic-api-key", "scoped", "name-only", "bad-re2"} {
		if reasons[id] == "" {
			t.Errorf("rule %q should be excluded with a reason", id)
		}
	}
	if len(g.GlobalAllow.SecretSHA256) != 1 || len(g.GlobalAllow.Regexes) != 1 || g.GlobalAllow.Stopwords[0] != "example" {
		t.Errorf("global allowlist = %+v", g.GlobalAllow)
	}
	again, err := Build([]byte(sampleTOML), "v1.2.3")
	if err != nil || !bytes.Equal(again, out) {
		t.Fatal("the output must depend on the input only")
	}
	if !strings.HasSuffix(string(out), "]}\n") || strings.Count(string(out), "\n") < 3 {
		t.Error("expected one rule per line")
	}
}

func TestBuildRejectsBadInput(t *testing.T) {
	if _, err := Build([]byte("not = [toml"), "v1"); err == nil {
		t.Error("a broken TOML file was accepted")
	}
	dup := sampleTOML + "\n[[rules]]\nid = \"demo-token\"\ndescription = \"again\"\nregex = '''y'''\n"
	if _, err := Build([]byte(dup), "v1"); err == nil {
		t.Error("a duplicate rule id was accepted")
	}
}

func TestUsable(t *testing.T) {
	tests := []struct {
		name string
		a    tomlAllowlist
		want bool
	}{
		{"regexes", tomlAllowlist{Regexes: []string{"x"}}, true},
		{"paths only", tomlAllowlist{Paths: []string{"x"}}, false},
		{"paths and regexes with AND", tomlAllowlist{Paths: []string{"p"}, Regexes: []string{"x"}, Condition: "AND"}, false},
		{"paths and regexes with OR", tomlAllowlist{Paths: []string{"p"}, Regexes: []string{"x"}}, true},
		{"empty", tomlAllowlist{}, false},
	}
	for _, tc := range tests {
		if got := usable(tc.a); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.toml")
	if err := os.WriteFile(in, []byte(sampleTOML), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-in", in, "-version", "v1"}, &stdout, &stderr); code != 0 || stdout.Len() == 0 {
		t.Fatalf("stdout run: code %d, %s", code, stderr.String())
	}
	out := filepath.Join(dir, "out.json")
	if code := run([]string{"-in", in, "-version", "v1", "-out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("file run: code %d, %s", code, stderr.String())
	}
	if b, err := os.ReadFile(out); err != nil || !bytes.Equal(b, stdout.Bytes()) {
		t.Fatalf("file output differs from stdout output: %v", err)
	}
	failures := map[string][]string{
		"missing flags": {},
		"bad flag":      {"-nope"},
		"missing input": {"-in", filepath.Join(dir, "none.toml"), "-version", "v1"},
		"unwritable":    {"-in", in, "-version", "v1", "-out", filepath.Join(dir, "no", "such", "dir", "x")},
	}
	for name, args := range failures {
		var so, se bytes.Buffer
		if code := run(args, &so, &se); code == 0 {
			t.Errorf("%s: exit code 0", name)
		}
	}
}
