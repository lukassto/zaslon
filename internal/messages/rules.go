package messages

import "strings"

// The built-in rules carry their English wording in the policy packs, which is
// the source of truth and what the hook, the CLI and the audit log use. The
// dashboard shows the intent and the reason of a rule in the reader's language,
// so de.yml and ru.yml hold one entry per rule and field, keyed by rule id.
// en.yml has no such keys on purpose: the hook's catalog stays as small as it
// was, and a rule without an entry is shown in English.

// Fields of a rule that a language translates.
const (
	RuleIntent = "intent"
	RuleReason = "reason"
)

const ruleKeyPrefix = "rule."

// RuleKey returns the catalog key of one text of a built-in rule.
func RuleKey(id, field string) string {
	return ruleKeyPrefix + id + "." + field
}

// ParseRuleKey is the inverse of [RuleKey]. It reports false for any other key.
func ParseRuleKey(key string) (id, field string, ok bool) {
	rest, ok := strings.CutPrefix(key, ruleKeyPrefix)
	if !ok {
		return "", "", false
	}
	i := strings.LastIndexByte(rest, '.')
	if i <= 0 {
		return "", "", false
	}
	return rest[:i], rest[i+1:], true
}

// Translator is implemented by a localized view. It answers only from the
// language table: a text without a translation is reported as missing, so the
// caller keeps the English text it has from the policy pack.
type Translator interface {
	// Translation returns the raw template of a key, placeholders unfilled,
	// because the dashboard shows a rule as written and not for one call.
	Translation(key string) (string, bool)
}

// Translation implements Translator.
func (l *localized) Translation(key string) (string, bool) {
	s, ok := l.table[key]
	return s, ok
}

// The checks of the doctor are a second set of texts in the same place. Their
// English is internal/doctor/texts.yml, which the terminal shows, and de.yml and
// ru.yml hold one entry per text id under this prefix. The doctor loads no
// language: the dashboard asks it for message ids and words them here.
const healthKeyPrefix = "health."

// HealthKey returns the catalog key of one text of the doctor, by its id in
// internal/doctor/texts.yml.
func HealthKey(id string) string { return healthKeyPrefix + id }

// ParseHealthKey is the inverse of [HealthKey]. It reports false for any other key.
func ParseHealthKey(key string) (id string, ok bool) {
	id, ok = strings.CutPrefix(key, healthKeyPrefix)
	return id, ok && id != ""
}
