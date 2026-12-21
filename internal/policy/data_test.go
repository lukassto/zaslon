package policy

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// TestEmbeddedFilesParseStrictly decodes every embedded data file with unknown
// keys rejected, and checks that a file with a typo in a key would fail.
func TestEmbeddedFilesParseStrictly(t *testing.T) {
	t.Parallel()
	entries, err := fs.Glob(dataFiles, "*/*.yaml")
	if err != nil || len(entries) == 0 {
		t.Fatalf("no embedded files: %v", err)
	}
	for _, name := range entries {
		raw, err := dataFiles.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var target any
		switch name {
		case "data/defaults.yaml":
			target = &Config{}
		case "data/lists.yaml":
			target = &ListsFile{}
		case "data/access.yaml":
			target = &AccessFile{}
		default:
			target = &PackFile{}
		}
		if err := decodeStrict(raw, target); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		// A typo must be an error: append an unknown top-level key.
		if err := decodeStrict(append(append([]byte(nil), raw...), []byte("\nunknown_key_for_test: 1\n")...), target); err == nil {
			t.Errorf("%s: an unknown key was accepted", name)
		}
	}
}

// loadConfig is the config of the YAML sources with an optional overlay.
func loadConfig(overlay []byte) (*Config, error) {
	tb, err := SourceTables()
	if err != nil {
		return nil, err
	}
	return configFrom(tb.Defaults, overlay)
}

func TestEveryPackFileIsListedAndEveryListedPackExists(t *testing.T) {
	t.Parallel()
	cfg, err := loadConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	files, _ := fs.Glob(dataFiles, "packs/*.yaml")
	listed := map[string]bool{}
	for _, p := range cfg.Packs {
		listed["packs/"+p+".yaml"] = true
	}
	for _, f := range files {
		if !listed[f] {
			t.Errorf("pack file %s is not listed in defaults.yaml", f)
		}
		delete(listed, f)
	}
	for f := range listed {
		t.Errorf("defaults.yaml lists %s, which does not exist", f)
	}
}

func loadAllSpecs(t *testing.T) []RuleSpec {
	t.Helper()
	cfg, err := loadConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]RuleSpec, 0, len(cfg.Packs)*8)
	for _, p := range cfg.Packs {
		var pf PackFile
		if err := loadEmbedded("packs/"+p+".yaml", &pf); err != nil {
			t.Fatal(err)
		}
		out = append(out, pf.Rules...)
	}
	return out
}

// fillerPattern matches words that add length and no information.
func fillerPattern() *regexp.Regexp {
	return regexp.MustCompile(`(?i)\b(please|simply|just|basically|obviously|very|really|kindly|actually)\b`)
}

func TestRuleTextsAreComplete(t *testing.T) {
	t.Parallel()
	ascii := regexp.MustCompile(`^[\x20-\x7e]*$`)
	for _, s := range loadAllSpecs(t) {
		if s.Reason == "" || s.Intent == "" && s.Verdict != Allow && !strings.HasPrefix(s.ID, "selfprotect.configured") {
			t.Errorf("rule %s: reason or intent is empty", s.ID)
		}
		for name, text := range map[string]string{"reason": s.Reason, "intent": s.Intent, "alternative": s.Alternative, "message": s.Message, "fix_suggestion": s.FixSuggestion} {
			if strings.ContainsAny(text, "\u2014\u2013") || strings.Contains(text, " - ") {
				t.Errorf("rule %s: %s has a dash that reads like machine text: %q", s.ID, name, text)
			}
			if !ascii.MatchString(text) {
				t.Errorf("rule %s: %s has non-ASCII text: %q", s.ID, name, text)
			}
			if w := fillerPattern().FindString(text); w != "" {
				t.Errorf("rule %s: %s contains the filler %q", s.ID, name, w)
			}
		}
		if strings.HasSuffix(s.Reason, "!") {
			t.Errorf("rule %s: reason must not shout", s.ID)
		}
	}
}

func TestEveryRuleCarriesExamples(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, s := range loadAllSpecs(t) {
		if seen[s.ID] {
			t.Errorf("duplicate id %s", s.ID)
		}
		seen[s.ID] = true
		if len(s.Examples.Match) == 0 || len(s.Examples.NotMatch) == 0 {
			t.Errorf("rule %s lacks a match or a not_match example", s.ID)
		}
		if !regexp.MustCompile(`^[a-z_]+\.[a-z0-9-]+$`).MatchString(s.ID) {
			t.Errorf("rule id %q is not pack.name", s.ID)
		}
	}
}

func TestEngineMessagesAreFilledFromConfig(t *testing.T) {
	t.Parallel()
	cfg, err := loadConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range cfg.messageTexts() {
		if strings.ContainsAny(text, "\u2014\u2013") {
			t.Errorf("message %s has a dash: %q", name, text)
		}
	}
}
