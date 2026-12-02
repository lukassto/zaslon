package canary

import (
	"strings"
	"testing"
)

func TestDefaultFormatsAreValid(t *testing.T) {
	f := mustFormats(t, mustConfig(t))
	want := []string{"api-key", "aws-credentials", "env-bundle", "github-token", "ssh-key"}
	if got := strings.Join(f.KindNames(), ","); got != strings.Join(want, ",") {
		t.Fatalf("kinds %s", got)
	}
}

func TestParseFormatsRejects(t *testing.T) {
	base := string(formatsYAML)
	cases := map[string]struct{ from, to string }{
		"unknown field":        {"values:", "extra: 1\nvalues:"},
		"version":              {"version: 1", "version: 9"},
		"poison overlaps":      {"alphabet: digits_outside_base32", "alphabet: base32"},
		"poison position":      {"at: 7,", "at: 99,"},
		"unknown alphabet":     {"alphabet: base32\n    length: 16", "alphabet: nope\n    length: 16"},
		"short value":          {"length: 16", "length: 4"},
		"bad algo":             {"algo: crc32-plus-one, alphabet: base62, length: 6}\n  api_key", "algo: crc32, alphabet: base62, length: 6}\n  api_key"},
		"short checksum":       {"alphabet: base62, length: 6}\n  api_key", "alphabet: base62, length: 2}\n  api_key"},
		"stripped in alphabet": {`digits_outside_base32: "0189"`, `digits_outside_base32: "01 9"`},
		"duplicate letters":    {`ssh_magic_first: "b"`, `ssh_magic_first: "bb"`},
		"non ascii":            {`ssh_magic_first: "b"`, `ssh_magic_first: "ü"`},
		"undefined value":      {"{github_token}\n", "{missing}\n"},
		"bad file name":        {`file_name: ".github_token"`, `file_name: "../x"`},
		"no placeholder":       {"      {github_token}\n", "      nothing\n"},
		"unguarded kind":       {"      {api_key}\n  ssh-key", "      {db_password}\n  ssh-key"},
		"prefix has quote":     {`prefix: "ghp_"`, `prefix: "gh'p_"`},
	}
	cfg := mustConfig(t)
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(base, c.from) {
				t.Fatalf("test pattern %q not found", c.from)
			}
			_, err := ParseFormats([]byte(strings.Replace(base, c.from, c.to, 1)), cfg)
			if !Is(err, IDFormatsInvalid) {
				t.Fatalf("want formats.invalid, got %v", err)
			}
		})
	}
}

func TestParseFormatsSyntaxAndEmpty(t *testing.T) {
	cfg := mustConfig(t)
	if _, err := ParseFormats([]byte("version: ["), cfg); !Is(err, IDFormatsInvalid) {
		t.Fatal(err)
	}
	if _, err := ParseFormats([]byte("version: 1\n"), cfg); !Is(err, IDFormatsInvalid) {
		t.Fatalf("no kinds must fail: %v", err)
	}
}

func TestRenderAndPlaceholders(t *testing.T) {
	tpl := "a {x} b {y_1} {x} {not closed {Bad} {}"
	if got := strings.Join(placeholders(tpl), ","); got != "x,y_1" {
		t.Fatal(got)
	}
	if got := render(tpl, map[string]string{"x": "1", "y_1": "2"}); got != "a 1 b 2 1 {not closed {Bad} {}" {
		t.Fatal(got)
	}
	if got := wrapLines("abcdef", 4); got != "abcd\nef" {
		t.Fatal(got)
	}
	if got := wrapLines("abcdef", 0); got != "abcdef" {
		t.Fatal(got)
	}
}
