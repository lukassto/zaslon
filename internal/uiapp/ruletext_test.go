package uiapp

import (
	"context"
	"slices"
	"sort"
	"testing"

	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
)

// builtinIDs lists the ids of the built-in rules, the set the dashboard shows.
func builtinIDs(t *testing.T) []string {
	t.Helper()
	list, err := policy.ListRules(nil)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(list))
	for _, r := range list {
		ids = append(ids, r.ID)
	}
	return ids
}

// TestEveryBuiltinRuleIsTranslatedAndNothingIsStale keeps the two language
// files and the policy packs in step: a new rule needs its German and Russian
// text in the same change, and a renamed or removed rule must not leave an
// entry behind.
func TestEveryBuiltinRuleIsTranslatedAndNothingIsStale(t *testing.T) {
	t.Parallel()
	ids := builtinIDs(t)
	locales, err := messages.SourceLocales()
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{"de", "ru"} {
		table := locales[tag]
		for _, id := range ids {
			for _, field := range []string{messages.RuleIntent, messages.RuleReason} {
				if table[messages.RuleKey(id, field)] == "" {
					t.Errorf("%s lacks %s", tag, messages.RuleKey(id, field))
				}
			}
		}
		var stale []string
		for key := range table {
			if id, _, ok := messages.ParseRuleKey(key); ok && !slices.Contains(ids, id) {
				stale = append(stale, key)
			}
		}
		sort.Strings(stale)
		for _, key := range stale {
			t.Errorf("%s has %s for a rule that does not exist", tag, key)
		}
	}
}

// TestRuleTextsFollowTheLanguageOfTheRequest: the list, the detail and the
// search word a built-in rule in the language of the request, English stays
// the text of the policy pack, and a rule of the user is never translated.
func TestRuleTextsFollowTheLanguageOfTheRequest(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	id := builtinIDs(t)[0]
	doc, err := policy.BuiltinRuleDoc(id)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := policy.ListRules(nil)
	locales, _ := messages.SourceLocales()

	en, err := r.b.RuleDetail(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if en.Rule.Summary != list[0].Intent || en.Reason != doc.Reason {
		t.Fatalf("English changed: %q / %q", en.Rule.Summary, en.Reason)
	}
	for _, tag := range []string{"de", "ru"} {
		ctx := param(tag)
		d, err := r.b.RuleDetail(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if want := locales[tag][messages.RuleKey(id, messages.RuleIntent)]; d.Rule.Summary != want || want == list[0].Intent {
			t.Errorf("%s summary = %q, want %q", tag, d.Rule.Summary, want)
		}
		if want := locales[tag][messages.RuleKey(id, messages.RuleReason)]; d.Reason != want {
			t.Errorf("%s reason = %q, want %q", tag, d.Reason, want)
		}
		if d.YAML != en.YAML {
			t.Errorf("%s: the rule as written must stay the same", tag)
		}
		l, _ := r.b.Rules(ctx)
		if len(l.Rules) == 0 || l.Rules[0].Summary != d.Rule.Summary {
			t.Errorf("%s: list and detail disagree", tag)
		}
	}
	// A language without a table is answered in English.
	other, _ := r.b.RuleDetail(param("fr"), id)
	if other.Reason != en.Reason {
		t.Errorf("fr reason = %q", other.Reason)
	}
}

// TestMissingRuleTranslationFallsBackToEnglish: a rule that a language has not
// translated yet keeps the English text of the policy pack.
func TestMissingRuleTranslationFallsBackToEnglish(t *testing.T) {
	t.Parallel()
	en, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	partial := en.WithLocales(map[string]map[string]string{"de": {messages.RuleKey("a.b", messages.RuleIntent): "Absicht"}}).For("de")
	if got := ruleText(partial, "a.b", messages.RuleIntent, "intent"); got != "Absicht" {
		t.Errorf("translated = %q", got)
	}
	if got := ruleText(partial, "a.b", messages.RuleReason, "reason"); got != "reason" {
		t.Errorf("missing = %q", got)
	}
	if got := ruleText(en, "a.b", messages.RuleIntent, "intent"); got != "intent" {
		t.Errorf("english = %q", got)
	}
}
