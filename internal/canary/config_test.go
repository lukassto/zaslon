package canary

import (
	"strings"
	"testing"
)

func TestDefaultConfigIsValid(t *testing.T) {
	cfg := mustConfig(t)
	if cfg.Limits.MaxCanaries == 0 || cfg.Plant.FileMode.Perm() != 0o600 || cfg.Plant.DirMode.Perm() != 0o700 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestParseConfigRejects(t *testing.T) {
	base := string(configYAML)
	cases := map[string]struct{ from, to string }{
		"unknown field":  {"paths:", "extra: 1\npaths:"},
		"version":        {"version: 1", "version: 2"},
		"zero canaries":  {"max_canaries: 32", "max_canaries: 0"},
		"tiny scan":      {"max_scan_bytes: 4194304", "max_scan_bytes: 10"},
		"hits":           {"max_hits: 16", "max_hits: 100000"},
		"anchors":        {"max_anchors_per_value: 2", "max_anchors_per_value: 0"},
		"unknown form":   {"[plain, base64,", "[plain, rot13,"},
		"unknown view":   {"views: [split, percent]", "views: [rot13]"},
		"no forms":       {"forms: [plain, base64, base64url, hex]", "forms: []"},
		"empty strip":    {`strip_chars: " \t\r\n\"'` + "`" + `\\"`, `strip_chars: ""`},
		"weak anchors":   {"min_anchor_bits: 64", "min_anchor_bits: 8"},
		"hash length":    {"prefix: \"canary:\"\n  length: 8", "prefix: \"canary:\"\n  length: 2"},
		"id length":      {"  length: 10", "  length: 2"},
		"id alphabet":    {`alphabet: "abcdefghijklmnopqrstuvwxyz234567"`, `alphabet: "../"`},
		"record suffix":  {`record_suffix: ".json"`, `record_suffix: "json"`},
		"lock name":      {`lock_name: ".lock"`, `lock_name: "a/b"`},
		"ignore file":    {`ignore_file: ".gitignore"`, `ignore_file: ".."`},
		"world readable": {`file_mode: "0600"`, `file_mode: "0644"`},
		"group dir":      {`dir_mode: "0700"`, `dir_mode: "0770"`},
		"mode not octal": {`file_mode: "0600"`, `file_mode: "rw"`},
		"ignore mode":    {`ignore_mode: "0644"`, `ignore_mode: "0666"`},
		"zero mode":      {`file_mode: "0600"`, `file_mode: "0"`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(base, c.from) {
				t.Fatalf("test pattern %q not found", c.from)
			}
			_, err := ParseConfig([]byte(strings.Replace(base, c.from, c.to, 1)))
			if !Is(err, IDConfigInvalid) {
				t.Fatalf("want config.invalid, got %v", err)
			}
		})
	}
}

func TestParseConfigSyntaxError(t *testing.T) {
	if _, err := ParseConfig([]byte("version: [")); !Is(err, IDConfigInvalid) {
		t.Fatal(err)
	}
}

func TestEveryMessageIDHasText(t *testing.T) {
	cat, err := LoadCatalogue()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range AllMessageIDs() {
		if text := cat.Text(id); text == string(id) || text == "" {
			t.Errorf("message %s missing", id)
		}
	}
	if got := cat.Text("no.such"); got != "no.such" {
		t.Fatalf("unknown id should fall back to the id, got %q", got)
	}
}

func TestErrorRendersCatalogueAndCause(t *testing.T) {
	err := newErr(IDKindUnknown, errCause, "x")
	if !strings.Contains(err.Error(), `unknown canary kind "x"`) || !strings.Contains(err.Error(), "cause") {
		t.Fatal(err)
	}
	if !Is(err, IDKindUnknown) || Is(err, IDPlantLimit) || Is(errCause, IDKindUnknown) {
		t.Fatal("Is is wrong")
	}
}

var errCause = &Error{ID: "cause-only"}
