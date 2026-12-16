package messages

import (
	_ "embed" // de.yml and ru.yml are part of the binary.
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// The dashboard shows a few texts of this catalog in the language of its
// reader: the Needs-you cards, relative times, health and learn sentences. Their
// translations live in one file per language, next to en.yml. A key that a
// language does not translate is answered in English, so a catalog may grow
// key by key. The hook, the CLI and the logs never ask for a language: they
// call [Catalog.Text], which is English and does not read any of this.

//go:embed de.yml
var germanYAML []byte

//go:embed ru.yml
var russianYAML []byte

// English is the language of the source catalog and the fallback of every key.
const English = "en"

// localeSources are the translation files, by language tag.
func localeSources() map[string][]byte {
	return map[string][]byte{"de": germanYAML, "ru": russianYAML}
}

// Locales returns the languages the dashboard can be answered in, English first.
func Locales() []string {
	sources := localeSources()
	tags := make([]string, 0, len(sources))
	for tag := range sources {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	return append([]string{English}, tags...)
}

// SourceLocales parses the translation files. The generator reads its input
// through it and a test proves the generated tables equal it.
func SourceLocales() (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	for tag, data := range localeSources() {
		c, err := Parse(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", tag, err)
		}
		out[tag] = c.templates
	}
	return out, nil
}

// Localizer is implemented by a catalog that can answer in another language.
type Localizer interface {
	// For returns the wording in a language. A language without a catalog, and
	// an empty tag, give the English catalog.
	For(tag string) Messages
}

// Retranslator is implemented by the localized view. It exists for text that
// another program rendered in English from this catalog (the doctor, the learn
// command): the dashboard cannot ask that program for another language, so the
// view finds the template that produced the text and renders it again.
type Retranslator interface {
	// Retranslate returns text in the language of the view when a template
	// whose key starts with one of the prefixes produced it and the language
	// translates that key. Any other text is returned unchanged.
	Retranslate(text string, prefixes ...string) string
}

type localeState struct {
	once  sync.Once
	byTag map[string]map[string]string
	// custom is set by WithLocales, so the embedded files are not read.
	custom  bool
	matches sync.Map // retranslation index by tag and prefixes
}

// WithLocales returns a copy of the catalog that answers in the given
// languages instead of the embedded ones.
func (c *Catalog) WithLocales(byTag map[string]map[string]string) *Catalog {
	out := &Catalog{templates: c.templates}
	out.loc.custom = true
	out.loc.byTag = byTag
	return out
}

func (c *Catalog) locales() map[string]map[string]string {
	c.loc.once.Do(func() {
		if c.loc.custom {
			return
		}
		if t := generatedLocales(); t != nil {
			c.loc.byTag = t
			return
		}
		c.loc.byTag, _ = SourceLocales()
	})
	return c.loc.byTag
}

// For implements Localizer.
func (c *Catalog) For(tag string) Messages {
	tag = primary(tag)
	if tag == "" || tag == English {
		return c
	}
	table, ok := c.locales()[tag]
	if !ok {
		return c
	}
	return &localized{c: c, tag: tag, table: table}
}

// localized looks a key up in its language first and in English second.
type localized struct {
	c     *Catalog
	tag   string
	table map[string]string
}

// Text implements Messages.
func (l *localized) Text(key string, kv ...string) string {
	if tmpl, ok := l.table[key]; ok {
		return fill(tmpl, kv, l.tag)
	}
	tmpl, ok := l.c.templates[key]
	if !ok {
		return l.c.Text(key)
	}
	return fill(tmpl, kv, English)
}

// primary reduces a tag such as de-AT or ru_RU to its language, lower case.
func primary(tag string) string {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if i := strings.IndexAny(tag, "-_"); i >= 0 {
		tag = tag[:i]
	}
	return tag
}

// Supported reports the language of a tag when the dashboard speaks it.
func Supported(tag string) (string, bool) {
	p := primary(tag)
	if p == English || slices.Contains(Locales(), p) {
		return p, p != ""
	}
	return "", false
}

// FromAcceptLanguage picks the first language of an Accept-Language header,
// in the order of its q values, that the dashboard speaks.
func FromAcceptLanguage(header string) (string, bool) {
	type item struct {
		tag string
		q   float64
	}
	var items []item
	for _, part := range strings.Split(header, ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		q := 1.0
		if v, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				continue
			}
			q = f
		}
		if q > 0 && tag != "" && tag != "*" {
			items = append(items, item{strings.TrimSpace(tag), q})
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].q > items[j].q })
	for _, it := range items {
		if tag, ok := Supported(it.tag); ok {
			return tag, true
		}
	}
	return "", false
}

// pluralHeadRe finds the start of {name, plural, ...}.
var pluralHeadRe = regexp.MustCompile(`\{([a-z][a-z0-9_]*), *plural, *`)

// isPluralWord says whether a word is a category a template may name.
func isPluralWord(w string) bool {
	switch w {
	case "zero", "one", "two", "few", "many", "other":
		return true
	}
	return false
}

// PluralCategories returns the categories a language needs in every plural
// block, so a translator has to write all of them.
func PluralCategories(tag string) []string {
	if primary(tag) == "ru" {
		return []string{"one", "few", "many", "other"}
	}
	return []string{"one", "other"}
}

// pluralCategory is the CLDR category of a whole number. A value that is not a
// whole number takes "other".
func pluralCategory(tag, value string) string {
	n, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return "other"
	}
	if primary(tag) == "ru" {
		switch {
		case n%10 == 1 && n%100 != 11:
			return "one"
		case n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14):
			return "few"
		}
		return "many"
	}
	if n == 1 {
		return "one"
	}
	return "other"
}

// expandPlurals replaces every {name, plural, one {...} other {...}} block by
// the form that fits the value of name. # inside a form stands for the value.
func expandPlurals(tmpl, tag string, params map[string]string) (string, error) {
	var b strings.Builder
	for {
		loc := pluralHeadRe.FindStringSubmatchIndex(tmpl)
		if loc == nil {
			b.WriteString(tmpl)
			return b.String(), nil
		}
		b.WriteString(tmpl[:loc[0]])
		body, rest, err := cutBlock(tmpl[loc[1]:])
		if err != nil {
			return "", err
		}
		forms, err := pluralForms(body)
		if err != nil {
			return "", err
		}
		value := params[tmpl[loc[2]:loc[3]]]
		form, ok := forms[pluralCategory(tag, value)]
		if !ok {
			form, ok = forms["other"]
		}
		if !ok {
			return "", errors.New("plural block without other")
		}
		b.WriteString(strings.ReplaceAll(form, "#", value))
		tmpl = rest
	}
}

// cutBlock splits s at the brace that closes a block opened before s.
func cutBlock(s string) (body, rest string, err error) {
	depth := 1
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return s[:i], s[i+1:], nil
			}
		}
	}
	return "", "", errors.New("unclosed block")
}

// pluralForms reads the "one {text} few {text}" part of a plural block.
func pluralForms(body string) (map[string]string, error) {
	forms := map[string]string{}
	for {
		body = strings.TrimLeft(body, " ")
		if body == "" {
			return forms, nil
		}
		i := strings.IndexByte(body, '{')
		if i < 0 {
			return nil, errors.New("plural form without text")
		}
		word := strings.TrimSpace(body[:i])
		if !isPluralWord(word) {
			return nil, fmt.Errorf("unknown plural category %q", word)
		}
		if _, dup := forms[word]; dup {
			return nil, fmt.Errorf("plural category %q twice", word)
		}
		text, rest, err := cutBlock(body[i+1:])
		if err != nil {
			return nil, err
		}
		forms[word], body = text, rest
	}
}

// CheckPlurals reports a plural block of a template that is malformed or that
// lacks a category the language needs. Tests run it over every translation.
func CheckPlurals(tmpl, tag string) error {
	for rest := tmpl; ; {
		loc := pluralHeadRe.FindStringIndex(rest)
		if loc == nil {
			return nil
		}
		body, after, err := cutBlock(rest[loc[1]:])
		if err != nil {
			return err
		}
		forms, err := pluralForms(body)
		if err != nil {
			return err
		}
		for _, need := range PluralCategories(tag) {
			if _, ok := forms[need]; !ok {
				return fmt.Errorf("plural block lacks %q", need)
			}
		}
		rest = after
	}
}
