package messages

import (
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The dashboard front end and this package show the same product in German and
// Russian, so both follow one glossary: ui/scripts/glossary.json. The front end
// enforces it with check-i18n.mjs, this test enforces it on de.yml and ru.yml.

const glossaryPath = "../../ui/scripts/glossary.json"

type glossaryRule struct {
	Use   []string `json:"use"`
	Avoid []string `json:"avoid"`
}

type glossaryTerm struct {
	ID   string                  `json:"id"`
	EN   string                  `json:"en"`
	Skip []string                `json:"skip"`
	Lang map[string]glossaryRule `json:"-"`
}

type glossary struct {
	Keep  []string       `json:"keep"`
	Terms []glossaryTerm `json:"terms"`
	// ServerSkip lists, per term id, key prefixes of this package where the
	// English word means something else than the term (a software release is
	// not a scoped release). The front end has no such keys.
	ServerSkip map[string][]string `json:"serverSkip"`
}

// loadGlossary reads the shared glossary. A term carries its rules under "de"
// and "ru", so the per-language part is decoded in a second pass.
func loadGlossary(t *testing.T, path string) glossary {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return parseGlossary(t, raw)
}

func parseGlossary(t *testing.T, raw []byte) glossary {
	t.Helper()
	var g glossary
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	var loose struct {
		Terms []map[string]json.RawMessage `json:"terms"`
	}
	if err := json.Unmarshal(raw, &loose); err != nil {
		t.Fatal(err)
	}
	for i, term := range loose.Terms {
		g.Terms[i].Lang = map[string]glossaryRule{}
		for _, tag := range []string{"de", "ru"} {
			if data, ok := term[tag]; ok {
				var r glossaryRule
				if err := json.Unmarshal(data, &r); err != nil {
					t.Fatal(err)
				}
				g.Terms[i].Lang[tag] = r
			}
		}
	}
	return g
}

var glossaryArg = regexp.MustCompile(`\{[A-Za-z0-9_]+\}`)

// glossaryProblems checks one translated message against English, like
// checkGlossary in ui/scripts/check-i18n.mjs. A plain {name} argument is data,
// not a word of the text.
func glossaryProblems(g glossary, tag, key, src, english string) []string {
	var out []string
	plain := func(v string) string { return glossaryArg.ReplaceAllString(v, " ") }
	for _, word := range g.Keep {
		if strings.Contains(english, word) && !strings.Contains(src, word) {
			out = append(out, tag+"/"+key+": \""+word+"\" must stay as written")
		}
	}
	for _, term := range g.Terms {
		rule, ok := term.Lang[tag]
		if !ok || hasPrefixIn(key, term.Skip) || hasPrefixIn(key, g.ServerSkip[term.ID]) {
			continue
		}
		if !regexp.MustCompile("(?i)" + term.EN).MatchString(plain(english)) {
			continue
		}
		matched := false
		for _, re := range rule.Use {
			if regexp.MustCompile("(?i)" + re).MatchString(plain(src)) {
				matched = true
			}
		}
		if !matched {
			out = append(out, tag+"/"+key+": glossary term \""+term.ID+"\" is not written as "+strings.Join(rule.Use, " or "))
		}
		for _, re := range rule.Avoid {
			if regexp.MustCompile("(?i)" + re).MatchString(plain(src)) {
				out = append(out, tag+"/"+key+": glossary term \""+term.ID+"\" must not be written as "+re)
			}
		}
	}
	return out
}

func hasPrefixIn(key string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return false
}

func TestTranslationsFollowGlossary(t *testing.T) {
	g := loadGlossary(t, glossaryPath)
	english, err := SourceTemplates()
	if err != nil {
		t.Fatal(err)
	}
	locales, err := SourceLocales()
	if err != nil {
		t.Fatal(err)
	}
	var problems []string
	for tag, cat := range locales {
		for key, src := range cat {
			en, ok := english[key]
			if !ok {
				continue
			}
			problems = append(problems, glossaryProblems(g, tag, key, src, en)...)
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}

func TestGlossaryCheckCatchesForbiddenTerms(t *testing.T) {
	g := parseGlossary(t, []byte(`{
		"keep": ["Zaslon"],
		"terms": [
			{"id": "session", "en": "\\bsessions?\\b",
			 "de": {"use": ["Session"], "avoid": ["Sitzung"]},
			 "ru": {"use": ["сесси"]}},
			{"id": "release", "en": "\\breleases?\\b", "ru": {"use": ["допуск"], "avoid": ["релиз"]}}
		],
		"serverSkip": {"release": ["doctor.update."]}
	}`))
	cases := []struct {
		name, tag, key, src, english string
		want                         int
	}{
		{"clean", "de", "a", "Die Session {id} läuft", "The session {id} runs", 0},
		{"forbidden word", "de", "a", "Die Sitzung läuft", "The session runs", 2},
		{"missing word", "ru", "a", "Звонок выполнен", "A session ran", 1},
		{"avoid pattern", "ru", "a", "Допуск и релиз", "A release", 1},
		{"skipped prefix", "ru", "doctor.update.x", "Новый релиз", "A new release", 0},
		{"keep word", "de", "a", "Der Wächter", "Zaslon guards", 1},
		{"argument is data", "de", "a", "Session {Sitzung}", "A session", 0},
	}
	for _, c := range cases {
		if got := glossaryProblems(g, c.tag, c.key, c.src, c.english); len(got) != c.want {
			t.Errorf("%s: got %v, want %d problems", c.name, got, c.want)
		}
	}
}
