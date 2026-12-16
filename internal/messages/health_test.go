package messages

import (
	"os"
	"slices"
	"sort"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const doctorTexts = "../doctor/texts.yml"

// terminalWords are the ids of the doctor that only its terminal report uses
// (internal/doctor.TextIDs leaves them out as well), so no language has them.
var terminalWords = []string{"badge.", "render.", "word."}

// englishHealthTexts reads the English of every text of the doctor, keyed like
// the translations. It reads the file and does not import the doctor, which
// sits above this package.
func englishHealthTexts(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(doctorTexts)
	if err != nil {
		t.Fatal(err)
	}
	var texts map[string]string
	if err := yaml.Unmarshal(raw, &texts); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for id, text := range texts {
		if !slices.ContainsFunc(terminalWords, func(p string) bool { return strings.HasPrefix(id, p) }) {
			out[HealthKey(id)] = text
		}
	}
	return out
}

// TestEveryHealthTextIsTranslatedAndNothingIsStale keeps the doctor and the two
// language files in step: a new text needs its German and Russian wording in
// the same change, and a removed one must not leave an entry behind. The
// placeholders stay the ones of the English text, because the dashboard fills
// them with paths, ids, commands and counts, and the glossary applies.
func TestEveryHealthTextIsTranslatedAndNothingIsStale(t *testing.T) {
	english := englishHealthTexts(t)
	if len(english) < 100 {
		t.Fatalf("only %d doctor texts found", len(english))
	}
	g := loadGlossary(t, glossaryPath)
	locales, err := SourceLocales()
	if err != nil {
		t.Fatal(err)
	}
	var problems []string
	for _, tag := range []string{"de", "ru"} {
		table := locales[tag]
		for key, en := range english {
			src, ok := table[key]
			if !ok || strings.TrimSpace(src) == "" {
				problems = append(problems, tag+" lacks "+key)
				continue
			}
			if want, got := Placeholders(en), Placeholders(src); !slices.Equal(want, got) {
				problems = append(problems, tag+"/"+key+": placeholders "+strings.Join(got, " ")+", English has "+strings.Join(want, " "))
			}
			problems = append(problems, glossaryProblems(g, tag, key, src, en)...)
		}
		for key := range table {
			if _, isHealth := ParseHealthKey(key); isHealth {
				if _, ok := english[key]; !ok {
					problems = append(problems, tag+" has "+key+" for a text that the doctor does not have")
				}
			}
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}

func TestHealthKeyRoundTrip(t *testing.T) {
	id, ok := ParseHealthKey(HealthKey("registered.none.detail"))
	if !ok || id != "registered.none.detail" {
		t.Fatalf("got %q %v", id, ok)
	}
	for _, k := range []string{"ui.time.now", "health.", "health", "rule.a.intent"} {
		if _, ok := ParseHealthKey(k); ok {
			t.Errorf("%q parsed as a health key", k)
		}
	}
}

// TestEveryCheckOfZaslonIsTranslated: the checks of Zaslon itself (titles,
// details, fixes and the item sentences that they join) are catalogue keys
// under doctor.zaslon., and a new one needs its German and Russian text in the
// same change. The timing report and the install hint are not check texts:
// the first is terminal output, the second a command.
func TestEveryCheckOfZaslonIsTranslated(t *testing.T) {
	english, err := SourceTemplates()
	if err != nil {
		t.Fatal(err)
	}
	locales, err := SourceLocales()
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for key := range english {
		if !strings.HasPrefix(key, "doctor.zaslon.") {
			continue
		}
		seen++
		for _, tag := range []string{"de", "ru"} {
			if strings.TrimSpace(locales[tag][key]) == "" {
				t.Errorf("%s lacks %s", tag, key)
			}
		}
	}
	if seen < 60 {
		t.Fatalf("only %d checks texts of Zaslon found", seen)
	}
}
