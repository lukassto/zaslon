package settings

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

var testOpts = Options{Binary: "/opt/zaslon/bin/zaslon", OnFailureBlock: true}

func fixture(tb testing.TB, name string) []byte {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		tb.Fatal(err)
	}
	return data
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, got) {
		t.Errorf("golden %s differs\nwant:\n%s\ngot:\n%s", name, want, got)
	}
}

func topKeys(t *testing.T, data []byte) []string {
	t.Helper()
	ms := members(data, rootValue(data))
	keys := make([]string, 0, len(ms))
	for _, m := range ms {
		keys = append(keys, m.key)
	}
	return keys
}

func TestInstallGolden(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	fixtures := []string{
		"empty.json", "empty_object.json", "basic_2space.json", "tabs.json", "compact.json",
		"other_tools_hooks.json", "hooks_without_events.json", "empty_hooks_object.json",
		"outdated_own.json", "mixed_group.json",
	}
	for _, name := range fixtures {
		t.Run(name, func(t *testing.T) {
			before := fixture(t, name)
			after, err := Install(before, testOpts)
			if err != nil {
				t.Fatal(err)
			}
			golden(t, strings.TrimSuffix(name, ".json")+".installed.golden.json", after)

			if !json.Valid(after) {
				t.Fatalf("result is not valid JSON:\n%s", after)
			}
			// Idempotent: a second run changes nothing.
			again, err := Install(after, testOpts)
			if err != nil || !bytes.Equal(again, after) {
				t.Errorf("not idempotent (err %v):\n%s", err, again)
			}
			// Exactly one pre and one post entry of ours, nothing else new.
			sum, err := Inspect(after)
			if err != nil {
				t.Fatal(err)
			}
			own := map[string]int{}
			for _, h := range sum.Hooks {
				if h.Own {
					own[h.Event]++
					wantFailure, wantMatcher := "block", Matcher
					if h.Event == "UserPromptSubmit" {
						// An observer must never block the prompt and has no matcher.
						wantFailure, wantMatcher = "", ""
					}
					if h.OnFailure != wantFailure || h.Binary != testOpts.Binary || h.Matcher != wantMatcher {
						t.Errorf("own entry wrong: %+v", h)
					}
				}
			}
			if own["PreToolUse"] != 1 || own["PostToolUse"] != 1 || own["UserPromptSubmit"] != 1 {
				t.Errorf("own entries = %v", own)
			}
			// Unrelated content survives: the other keys keep their order and
			// their bytes.
			var b, a map[string]json.RawMessage
			if len(bytes.TrimSpace(before)) > 0 {
				_ = json.Unmarshal(before, &b)
				_ = json.Unmarshal(after, &a)
				for k, v := range b {
					if k == "hooks" {
						continue
					}
					if !bytes.Equal(a[k], v) {
						t.Errorf("key %q changed: %s -> %s", k, v, a[k])
					}
				}
				var kb []string
				for _, k := range topKeys(t, before) {
					if k != "hooks" {
						kb = append(kb, k)
					}
				}
				var ka []string
				for _, k := range topKeys(t, after) {
					if k != "hooks" {
						ka = append(ka, k)
					}
				}
				if !reflect.DeepEqual(kb, ka) {
					t.Errorf("key order changed: %v -> %v", kb, ka)
				}
			}
			// Other tools' hooks are still there.
			if strings.Contains(string(before), "other-guard") && !strings.Contains(string(after), "other-guard") {
				t.Error("another tool's hook was lost")
			}
		})
	}
}

func TestUninstallRestores(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	// For documents that had no Zaslon entry, install then uninstall gives
	// the original bytes back.
	for _, name := range []string{"basic_2space.json", "tabs.json", "compact.json", "other_tools_hooks.json", "hooks_without_events.json"} {
		t.Run(name, func(t *testing.T) {
			before := fixture(t, name)
			installed, err := Install(before, testOpts)
			if err != nil {
				t.Fatal(err)
			}
			removed, err := Uninstall(installed)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(removed, before) {
				t.Errorf("uninstall did not restore the file\nwant:\n%s\ngot:\n%s", before, removed)
			}
		})
	}
}

func TestUninstallCases(t *testing.T) {
	tests := []struct {
		name, in string
		want     string // compact JSON, compared semantically
		same     bool   // result must equal the input bytes
	}{
		{"nothing to remove", `{"a": 1}`, "", true},
		{"empty hooks kept when untouched", `{"hooks": {}, "a": 1}`, "", true},
		{"only our group", `{"hooks":{"PreToolUse":[{"matcher":"x","hooks":[{"type":"command","command":"/z/zaslon hook pre"}]}]},"a":1}`, `{"a":1}`, false},
		{"our hook next to another in a group", `{"hooks":{"PreToolUse":[{"hooks":[{"type":"command","command":"x"},{"type":"command","command":"/z/zaslon hook pre"}]}]}}`, `{"hooks":{"PreToolUse":[{"hooks":[{"type":"command","command":"x"}]}]}}`, false},
		{"other events stay", `{"hooks":{"Stop":[{"hooks":[]}],"PostToolUse":[{"hooks":[{"type":"command","command":"/z/zaslon hook post"}]}]}}`, `{"hooks":{"Stop":[{"hooks":[]}]}}`, false},
		{"quoted path", `{"hooks":{"PreToolUse":[{"hooks":[{"type":"command","command":"'/my dir/zaslon' hook pre"}]}]}}`, `{}`, false},
		{"exec form", `{"hooks":{"PreToolUse":[{"hooks":[{"type":"command","command":"/z/zaslon","args":["hook","pre"]}]}]}}`, `{}`, false},
		{"lookalikes stay", `{"hooks":{"PreToolUse":[{"hooks":[{"type":"command","command":"/z/zaslon hook pre extra"},{"type":"command","command":"/z/zaslon-x hook pre"},{"type":"http","command":"/z/zaslon hook pre"}]}]}}`, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Uninstall([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if tt.same {
				if string(got) != tt.in {
					t.Errorf("changed: %s", got)
				}
				return
			}
			if !json.Valid(got) {
				t.Fatalf("invalid JSON: %s", got)
			}
			var g, w any
			_ = json.Unmarshal(got, &g)
			_ = json.Unmarshal([]byte(tt.want), &w)
			if !reflect.DeepEqual(g, w) {
				t.Errorf("got %s want %s", got, tt.want)
			}
		})
	}
}

func TestInstallErrors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	tests := []struct {
		name, in, want string
		opts           Options
	}{
		{"comments", "{\n// no\n}", "not valid JSON", testOpts},
		{"trailing comma", `{"a":1,}`, "not valid JSON", testOpts},
		{"bom", "\ufeff{}", "not valid JSON", testOpts},
		{"array", `[]`, "not a JSON object", testOpts},
		{"hooks string", `{"hooks":"x"}`, "not a JSON object", testOpts},
		{"event object", `{"hooks":{"PreToolUse":{}}}`, "not a JSON array", testOpts},
		{"duplicate hooks", `{"hooks":{},"hooks":{}}`, "appears 2 times", testOpts},
		{"relative binary", `{}`, "not absolute", Options{Binary: "zaslon"}},
		{"unclean binary", `{}`, "not clean", Options{Binary: "/a/../b/zaslon"}},
		{"wrong name", `{}`, "must be named zaslon", Options{Binary: "/a/other"}},
		{"newline in path", `{}`, "control character", Options{Binary: "/a\n/zaslon"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Install([]byte(tt.in), tt.opts)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestInstallOptions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	out, err := Install([]byte(`{}`), Options{Binary: "/Applications/My Tools/zaslon", TimeoutSeconds: 5})
	if err != nil {
		t.Fatal(err)
	}
	sum, err := Inspect(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range sum.Hooks {
		if h.OnFailure != "" {
			t.Errorf("onFailure must be absent when not requested: %+v", h)
		}
		if h.Binary != "/Applications/My Tools/zaslon" || h.Timeout == nil || *h.Timeout != 5 {
			t.Errorf("entry wrong: %+v", h)
		}
	}
	if !strings.Contains(string(out), `"command": "'/Applications/My Tools/zaslon' hook pre"`) {
		t.Errorf("path not quoted:\n%s", out)
	}
}

func TestInstallUpdatesOutdatedEntry(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	out, err := Install(fixture(t, "outdated_own.json"), testOpts)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "/old/place") || strings.Count(string(out), "zaslon hook pre") != 1 {
		t.Errorf("old entry not replaced:\n%s", out)
	}
	out, err = Install(fixture(t, "mixed_group.json"), testOpts)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "/old/zaslon") || !strings.Contains(string(out), "other-guard") {
		t.Errorf("mixed group handled wrong:\n%s", out)
	}
}

func TestParseOwn(t *testing.T) {
	tests := []struct {
		cmd      string
		args     []string
		ok       bool
		bin, arg string
	}{
		{"/a/zaslon hook pre", nil, true, "/a/zaslon", "pre"},
		{"'/a b/zaslon' hook post", nil, true, "/a b/zaslon", "post"},
		{`"/a b/zaslon" hook pre`, nil, true, "/a b/zaslon", "pre"},
		{`/a\ b/zaslon hook pre`, nil, true, "/a b/zaslon", "pre"},
		{"/a/zaslon", []string{"hook", "pre"}, true, "/a/zaslon", "pre"},
		{`C:\x\zaslon.exe hook pre`, nil, false, "", ""},
		{"zaslon hook pre", nil, true, "zaslon", "pre"},
		{"/a/zaslon hook scan", nil, false, "", ""},
		{"/a/zaslon hook", nil, false, "", ""},
		{"/a/other hook pre", nil, false, "", ""},
		{"", nil, false, "", ""},
		{"/a/zaslon hook pre && rm -rf /", nil, false, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.cmd, func(t *testing.T) {
			bin, arg, ok := ParseOwn(tt.cmd, tt.args)
			if ok != tt.ok || bin != tt.bin || arg != tt.arg {
				t.Errorf("got %q %q %v", bin, arg, ok)
			}
		})
	}
}

func TestCommandLineRoundTrip(t *testing.T) {
	for _, bin := range []string{"/a/zaslon", "/with space/zaslon", "/it's/zaslon", "/a;b/$HOME/zaslon", "/ü/zaslon"} {
		gotBin, arg, ok := ParseOwn(CommandLine(bin, "pre"), nil)
		if !ok || gotBin != bin || arg != "pre" {
			t.Errorf("%q: got %q %q %v from %q", bin, gotBin, arg, ok, CommandLine(bin, "pre"))
		}
	}
}

func TestPrintable(t *testing.T) {
	if got := Printable("a\x1b[0m\n\u202eb"); got != "a?[0m??b" {
		t.Errorf("got %q", got)
	}
}

func FuzzInstall(f *testing.F) {
	for _, n := range []string{"empty.json", "basic_2space.json", "tabs.json", "compact.json", "other_tools_hooks.json", "outdated_own.json", "mixed_group.json", "empty_hooks_object.json"} {
		f.Add(fixture(f, n))
	}
	f.Add([]byte(`{"hooks":{"PreToolUse":[{"hooks":[{"type":"command","command":"/z/zaslon hook pre"}]}]}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		out, err := Install(data, testOpts)
		if err != nil {
			return
		}
		if !json.Valid(out) {
			t.Fatalf("invalid JSON produced from %q:\n%s", data, out)
		}
		again, err := Install(out, testOpts)
		if err != nil || !bytes.Equal(again, out) {
			t.Fatalf("not idempotent for %q (err %v)", data, err)
		}
		if _, err := Uninstall(out); err != nil {
			t.Fatalf("uninstall failed: %v", err)
		}
		un, _ := Uninstall(out)
		if !json.Valid(un) {
			t.Fatalf("uninstall produced invalid JSON: %s", un)
		}
		if sum, err := Inspect(un); err == nil {
			for _, h := range sum.Hooks {
				if h.Own {
					t.Fatalf("own entry survived uninstall: %+v", h)
				}
			}
		}
	})
}

func TestInstallCustomMatcher(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	opts := testOpts
	opts.Matcher = "^(Bash|Read)$"
	after, err := Install(nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	sum, err := Inspect(after)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range sum.Hooks {
		if h.Own && h.Event != "UserPromptSubmit" && h.Matcher != opts.Matcher {
			t.Errorf("matcher = %q, want %q", h.Matcher, opts.Matcher)
		}
	}
}
