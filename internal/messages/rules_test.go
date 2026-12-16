package messages

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const packsGlob = "../policy/packs/*.yaml"

// englishRuleTexts reads the English intent and reason of every built-in rule
// from the policy packs, keyed like the translations. It reads the files and
// does not import the policy package, which sits above this one.
func englishRuleTexts(t *testing.T) map[string]string {
	t.Helper()
	files, err := filepath.Glob(packsGlob)
	if err != nil || len(files) == 0 {
		t.Fatalf("no policy packs found: %v", err)
	}
	out := map[string]string{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Rules []struct {
				ID     string `yaml:"id"`
				Intent string `yaml:"intent"`
				Reason string `yaml:"reason"`
			} `yaml:"rules"`
		}
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		for _, r := range doc.Rules {
			out[RuleKey(r.ID, RuleIntent)] = r.Intent
			out[RuleKey(r.ID, RuleReason)] = r.Reason
		}
	}
	return out
}

// TestRuleTranslationsKeepTheEnglishPlaceholders: a rule text is shown as
// written, so a placeholder that a translation drops or invents would show a
// word that the English text does not have. The same pass keeps the glossary.
func TestRuleTranslationsKeepTheEnglishPlaceholders(t *testing.T) {
	english := englishRuleTexts(t)
	g := loadGlossary(t, glossaryPath)
	locales, err := SourceLocales()
	if err != nil {
		t.Fatal(err)
	}
	var problems []string
	for tag, table := range locales {
		for key, src := range table {
			if _, _, ok := ParseRuleKey(key); !ok {
				continue
			}
			en, ok := english[key]
			if !ok {
				continue // the stale ids are reported by uiapp, which knows the bundle
			}
			if want, got := Placeholders(en), Placeholders(src); !slices.Equal(want, got) {
				problems = append(problems, tag+"/"+key+": placeholders "+strings.Join(got, " ")+", English has "+strings.Join(want, " "))
			}
			problems = append(problems, glossaryProblems(g, tag, key, src, en)...)
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}

func TestRuleKeyRoundTrip(t *testing.T) {
	id, field, ok := ParseRuleKey(RuleKey("git.force-push", RuleReason))
	if !ok || id != "git.force-push" || field != RuleReason {
		t.Fatalf("got %q %q %v", id, field, ok)
	}
	for _, k := range []string{"ui.time.now", "rule.", "rule.x", "rules.a.intent"} {
		if _, _, ok := ParseRuleKey(k); ok {
			t.Errorf("%q parsed as a rule key", k)
		}
	}
}
