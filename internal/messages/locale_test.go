package messages_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/messages"
)

func localized(t *testing.T, tag string) messages.Messages {
	t.Helper()
	return catalog(t).For(tag)
}

func TestLocalesAreEnglishGermanRussian(t *testing.T) {
	if got := strings.Join(messages.Locales(), ","); got != "en,de,ru" {
		t.Fatalf("locales = %s", got)
	}
}

func TestPerLocaleLookups(t *testing.T) {
	cases := []struct{ tag, key, kv, want string }{
		{"en", "ui.time.now", "", "just now"},
		{"de", "ui.time.now", "", "gerade eben"},
		{"ru", "ui.time.now", "", "только что"},
		{"de", "ui.need.label.fix", "", "Behebung"},
		{"ru", "ui.need.label.fix", "", "Исправление"},
		{"de-AT", "ui.need.value.all_projects", "", "alle Projekte"},
		{"ru_RU", "ui.need.value.all_projects", "", "все проекты"},
		{"DE", "ui.time.left_hm", "h=2,m=5", "2 Std. 5 Min."},
		{"ru", "ui.time.min_ago", "n=7", "7 мин назад"},
	}
	for _, c := range cases {
		var kv []string
		for _, p := range strings.Split(c.kv, ",") {
			if k, v, ok := strings.Cut(p, "="); ok {
				kv = append(kv, k, v)
			}
		}
		if got := localized(t, c.tag).Text(c.key, kv...); got != c.want {
			t.Errorf("%s %s = %q, want %q", c.tag, c.key, got, c.want)
		}
	}
}

func TestEnglishFallbackPerKeyAndForUnknownLocales(t *testing.T) {
	en := catalog(t)
	partial := en.WithLocales(map[string]map[string]string{"de": {"ui.time.now": "gerade eben"}})
	if got := partial.For("de").Text("ui.time.now"); got != "gerade eben" {
		t.Errorf("translated key = %q", got)
	}
	// A key the language does not have is English, with its parameters.
	if got := partial.For("de").Text("ui.time.min_ago", "n", "3"); got != "3 min ago" {
		t.Errorf("missing key = %q", got)
	}
	if got := partial.For("de").Text("no.such.key"); got != "[missing message key] no.such.key" {
		t.Errorf("unknown key = %q", got)
	}
	for _, tag := range []string{"", "en", "xx", "fr-CA", "pseudo", "zz_ZZ"} {
		if got := partial.For(tag).Text("ui.time.now"); got != "just now" {
			t.Errorf("language %q = %q, want English", tag, got)
		}
		if got := en.For(tag).Text("ui.time.min_ago", "n", "3"); tag != "" && tag != "en" && got != "3 min ago" {
			t.Errorf("language %q on the real catalog = %q", tag, got)
		}
	}
}

func TestRussianPlurals(t *testing.T) {
	ru := localized(t, "ru")
	want := map[string]string{
		"0": "0 вызовов", "1": "1 вызов", "2": "2 вызова", "4": "4 вызова", "5": "5 вызовов", "11": "11 вызовов", "12": "12 вызовов",
		"14": "14 вызовов", "21": "21 вызов", "22": "22 вызова", "25": "25 вызовов", "101": "101 вызов", "111": "111 вызовов", "112": "112 вызовов",
		"1.5": "1.5 вызова",
	}
	for n, w := range want {
		if got := ru.Text("ui.need.value.calls", "calls", n); got != w {
			t.Errorf("%s: %q, want %q", n, got, w)
		}
	}
}

func TestGermanPlurals(t *testing.T) {
	de := localized(t, "de")
	for n, w := range map[string]string{"0": "0 Aufrufe", "1": "1 Aufruf", "2": "2 Aufrufe", "21": "21 Aufrufe"} {
		if got := de.Text("ui.need.value.calls", "calls", n); got != w {
			t.Errorf("%s: %q, want %q", n, got, w)
		}
	}
	if got := de.Text("ui.need.value.times_days", "runs", "4", "days", "1"); got != "4 Mal an 1 Tag" {
		t.Errorf("times_days = %q", got)
	}
}

func TestPluralValueIsSanitizedNotInterpreted(t *testing.T) {
	// A value that is no whole number takes the "other" form and is inserted as text.
	got := localized(t, "ru").Text("ui.need.value.calls", "calls", "{runs}")
	if got != "{runs} вызова" {
		t.Errorf("got %q", got)
	}
}

func TestAcceptLanguage(t *testing.T) {
	cases := map[string]string{
		"de":                      "de",
		"de-DE,de;q=0.9,en;q=0.8": "de",
		"fr, ru;q=0.5, de;q=0.9":  "ru-less",
		"en;q=0.4, ru;q=0.8":      "ru",
		"*":                       "",
		"":                        "",
		"fr, ja;q=0.5":            "",
		"de;q=0, ru":              "ru",
		"de;q=bad, ru":            "ru",
		"EN-gb":                   "en",
	}
	cases["fr, ru;q=0.5, de;q=0.9"] = "de"
	for header, want := range cases {
		got, ok := messages.FromAcceptLanguage(header)
		if got != want || ok != (want != "") {
			t.Errorf("%q = %q %v, want %q", header, got, ok, want)
		}
	}
}

// translations returns the source files of the translations.
func translations(t *testing.T) map[string]map[string]string {
	t.Helper()
	m, err := messages.SourceLocales()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestTranslationsMatchTheEnglishCatalog(t *testing.T) {
	en := catalog(t)
	for tag, table := range translations(t) {
		for key, tmpl := range table {
			_, _, isRule := messages.ParseRuleKey(key)
			_, isHealth := messages.ParseHealthKey(key)
			if !isRule && !isHealth {
				// A rule text has its English in the policy pack, uiapp checks it there. A health text has it in internal/doctor/texts.yml, a messages test checks it there.
				src, ok := en.Template(key)
				if !ok {
					t.Errorf("%s: key %q is not in en.yml", tag, key)
					continue
				}
				if want, got := messages.Placeholders(src), messages.Placeholders(tmpl); !slices.Equal(want, got) {
					t.Errorf("%s: %q has placeholders %v, English has %v", tag, key, got, want)
				}
			}
			if err := messages.CheckPlurals(tmpl, tag); err != nil {
				t.Errorf("%s: %q: %v", tag, key, err)
			}
			if strings.Contains(tmpl, "—") || strings.Contains(tmpl, " – ") || strings.ContainsAny(tmpl, "\u200b\u202e\u2066") {
				t.Errorf("%s: %q holds a dash that reads as machine written or an invisible character", tag, key)
			}
		}
	}
}

func TestEveryDashboardKeyIsTranslated(t *testing.T) {
	en := catalog(t)
	for tag, table := range translations(t) {
		for _, key := range en.Keys() {
			if !strings.HasPrefix(key, "ui.") && !strings.HasPrefix(key, "app.probation.signal.") && !strings.HasPrefix(key, "cli.learn.json_") {
				continue
			}
			if _, ok := table[key]; !ok {
				t.Errorf("%s lacks %q", tag, key)
			}
		}
	}
}

func TestRetranslateFindsTheTemplateThatProducedTheText(t *testing.T) {
	en := catalog(t)
	prefixes := []string{"doctor.zaslon.", "cli.learn.json_"}
	checked := 0
	for tag, table := range translations(t) {
		view := localized(t, tag).(messages.Retranslator)
		for key := range table {
			if !strings.HasPrefix(key, prefixes[0]) && !strings.HasPrefix(key, prefixes[1]) {
				continue
			}
			src, _ := en.Template(key)
			var kv []string
			for i, p := range messages.Placeholders(src) {
				kv = append(kv, p, "value"+string(rune('A'+i)))
			}
			english := en.Text(key, kv...)
			got := view.Retranslate(english, prefixes...)
			want := localized(t, tag).Text(key, kv...)
			// A fragment with too little fixed text is deliberately not matched.
			if got == english && want != english {
				continue
			}
			if got != want {
				t.Errorf("%s %s: got %q, want %q", tag, key, got, want)
			}
			checked++
		}
	}
	if checked < 100 {
		t.Errorf("only %d texts were reworded, the matcher is broken", checked)
	}
}

func TestRetranslateLeavesOtherTextAlone(t *testing.T) {
	view := localized(t, "de").(messages.Retranslator)
	for _, text := range []string{"", "something else entirely", "No config file at x, the built-in defaults apply. And more."} {
		if got := view.Retranslate(text, "doctor.zaslon."); got != text {
			t.Errorf("%q became %q", text, got)
		}
	}
	// Only the listed prefixes count.
	text := "Config file /tmp/c.yml loaded."
	if got := view.Retranslate(text, "cli."); got != text {
		t.Errorf("a prefix that does not cover the key reworded %q", got)
	}
	if got := view.Retranslate(text, "doctor.zaslon."); got != "Konfigurationsdatei /tmp/c.yml geladen." {
		t.Errorf("got %q", got)
	}
}

func TestEnglishTextIgnoresTranslations(t *testing.T) {
	// A catalog that holds a German text for a key still answers English in
	// Text: that is the path of the hook and the CLI.
	en := catalog(t).WithLocales(map[string]map[string]string{"de": {"ui.time.now": "gerade eben"}})
	if got := en.Text("ui.time.now"); got != "just now" {
		t.Errorf("Text = %q", got)
	}
	// And a plural block of a translation is not read by Text either.
	if got := catalog(t).Text("ui.need.value.calls", "calls", "3"); got != "3 calls" {
		t.Errorf("Text = %q", got)
	}
}

// localeAPI is every name of this package that reads or chooses a language.
var localeAPI = []string{"Localizer", "Retranslator", "Translator", "RuleKey", "ParseRuleKey", "HealthKey", "ParseHealthKey", "RuleIntent", "RuleReason", "Supported", "FromAcceptLanguage", "Locales", "SourceLocales", "PluralCategories", "CheckPlurals", "English"}

// TestHookAndCLINeverReadALocale proves it from the source: the packages of the
// hook path, the CLI and the guard commands do not use any name of the language
// API, and do not call the methods that need it.
func TestHookAndCLINeverReadALocale(t *testing.T) {
	dirs := []string{"../hook", "../app", "../cli", "../policy", "../doctor", "../learn", "../approval", "../audit", "../../cmd/zaslon"}
	checked := 0
	for _, dir := range dirs {
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			checked++
			ast.Inspect(file, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "messages" && slices.Contains(localeAPI, sel.Sel.Name) {
					t.Errorf("%s uses messages.%s", f, sel.Sel.Name)
				}
				if slices.Contains([]string{"Retranslate", "WithLocales"}, sel.Sel.Name) {
					t.Errorf("%s calls %s", f, sel.Sel.Name)
				}
				return true
			})
		}
	}
	if checked < 50 {
		t.Fatalf("scanned only %d files", checked)
	}
}
