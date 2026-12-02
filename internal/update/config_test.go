package update

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func TestDefaultConfigIsValid(t *testing.T) {
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Repository == "" || !strings.HasPrefix(cfg.APIBaseURL, "https://") || len(cfg.RefuseEnv) != 2 {
		t.Fatalf("defaults look wrong: %+v", cfg)
	}
}

func TestParseConfigRefusals(t *testing.T) {
	good := string(defaultsYAML)
	tests := map[string]string{
		"unknown key":    good + "\nbogus: 1\n",
		"not yaml":       ":\n  - [",
		"http api":       strings.Replace(good, "api_base_url: https://api.github.com", "api_base_url: http://api.github.com", 1),
		"api not listed": strings.Replace(good, "api_base_url: https://api.github.com", "api_base_url: https://other.example", 1),
		"bad repo":       strings.Replace(good, "repository: lukassto/zaslon", "repository: nope", 1),
		"zero limit":     strings.Replace(good, "api_bytes: 4194304", "api_bytes: 0", 1),
		"bad duration":   strings.Replace(good, "request: 30s", "request: soon", 1),
		"bad format":     strings.Replace(good, "default: tar.gz", "default: rar", 1),
		"no placeholder": strings.Replace(good, "{project}_{version}_{os}_{arch}", "static", 1),
		"bad platform":   strings.Replace(good, "linux/amd64", "linux", 1),
		"no yes answer":  strings.Replace(good, "yes_answers: [y, yes]", "yes_answers: []", 1),
		"path in name":   strings.Replace(good, "binary_name: zaslon", "binary_name: ../zaslon", 1),
		"host with path": strings.Replace(good, "  - github.com\n", "  - github.com/x\n", 1),
		"no args":        strings.Replace(good, "args: [version]", "args: []", 1),
		"stage pattern":  strings.Replace(good, "stage_pattern: .zaslon-update-*", "stage_pattern: fixed", 1),
		"no hosts":       regexp.MustCompile(`(?s)allowed_hosts:.*?refuse_env`).ReplaceAllString(good, "allowed_hosts: []\nrefuse_env"),
		"no gh":          strings.Replace(good, "command: gh", "command: \"\"", 1),
		"empty path":     strings.Replace(good, "latest_path: /repos/{repository}/releases/latest", "latest_path: \"\"", 1),
	}
	for name, doc := range tests {
		if _, err := ParseConfig([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCatalogueCoversEveryKeyUsedInCode(t *testing.T) {
	cat, err := DefaultCatalogue()
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob("*.go")
	re := regexp.MustCompile(`"((?:error|update|reason)\.[a-z_]+)"`)
	used := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			used[m[1]] = true
		}
	}
	if len(used) < 30 {
		t.Fatalf("only %d keys found, the scan is broken", len(used))
	}
	for k := range used {
		if !cat.Has(k) {
			t.Errorf("key %q is used in code but missing from text.yml", k)
		}
	}
	var unused []string
	for _, k := range cat.Keys() {
		if !used[k] {
			unused = append(unused, k)
		}
	}
	sort.Strings(unused)
	if len(unused) > 0 {
		t.Errorf("keys in text.yml that no code uses: %v", unused)
	}
}

func TestCataloguePlaceholdersAreFilled(t *testing.T) {
	cat, _ := DefaultCatalogue()
	for _, k := range cat.Keys() {
		if strings.Contains(cat.Template(k), "—") || strings.Contains(cat.Template(k), " – ") {
			t.Errorf("%s: dash style", k)
		}
	}
}

func TestTextRendering(t *testing.T) {
	cat, err := ParseCatalogue([]byte("a: \"x {n} y {m} {n}\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := cat.Text("a", "n", "{m}", "m", "M\x1b[0m"); got != "x {m} y M?[0m {m}" {
		t.Errorf("got %q", got)
	}
	if got := cat.Text("a"); got != "x {n} y {m} {n}" {
		t.Errorf("got %q", got)
	}
	if got := cat.Text("nope\n"); !strings.Contains(got, "[missing text]") {
		t.Errorf("got %q", got)
	}
	if got := cat.Text("a", "n", strings.Repeat("z", 1000)); len(got) > 700 {
		t.Errorf("param not bounded: %d", len(got))
	}
	if _, err := ParseCatalogue([]byte("a: [1]")); err == nil {
		t.Error("non-string accepted")
	}
	if got := expand("open { brace", nil); got != "open { brace" {
		t.Errorf("got %q", got)
	}
}
