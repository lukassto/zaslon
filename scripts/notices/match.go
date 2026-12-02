package main

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// wildcard marks a holder or project name in a template. It matches one to
// thirteen words, because the standard texts name their copyright holder.
const wildcard = "@@"

const wildcardPattern = `\S+(?: \S+){0,12}?`

var errEmptyTemplate = errors.New("template has no words")

type template struct {
	id string
	re *regexp.Regexp
}

// matcher identifies standard licence texts inside a licence file. A file may
// hold several licences, so every template that occurs is reported.
type matcher struct {
	templates []template
	markers   []marker
}

// normalise reduces text to lower case words separated by single spaces.
// Punctuation, bullets and line breaks differ between copies of one licence, and
// so do list numbers, so single digits are dropped as well.
func normalise(s string) string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return r != '@' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	words = slices.DeleteFunc(words, func(w string) bool {
		return len(w) == 1 && w[0] >= '0' && w[0] <= '9'
	})
	return strings.Join(words, " ")
}

// newMatcher reads dir/<SPDX id>/<variant>.txt. Every variant of an id is a
// complete text or a distinctive notice that identifies the licence.
func newMatcher(fsys fs.FS, dir string, markers []marker) (*matcher, error) {
	ids, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("read templates: %w", err)
	}
	m := &matcher{markers: markers}
	for _, id := range ids {
		ts, err := loadVariants(fsys, dir+"/"+id.Name(), id.Name())
		if err != nil {
			return nil, err
		}
		m.templates = append(m.templates, ts...)
	}
	return m, nil
}

func loadVariants(fsys fs.FS, dir, id string) ([]template, error) {
	variants, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("read templates for %s: %w", id, err)
	}
	out := make([]template, 0, len(variants))
	for _, v := range variants {
		src, err := fs.ReadFile(fsys, dir+"/"+v.Name())
		if err != nil {
			return nil, fmt.Errorf("read template %s/%s: %w", id, v.Name(), err)
		}
		re, err := compileTemplate(string(src))
		if err != nil {
			return nil, fmt.Errorf("template %s/%s: %w", id, v.Name(), err)
		}
		out = append(out, template{id: id, re: re})
	}
	return out, nil
}

func compileTemplate(src string) (*regexp.Regexp, error) {
	words := strings.Fields(normalise(src))
	if len(words) == 0 {
		return nil, errEmptyTemplate
	}
	parts := make([]string, len(words))
	for i, w := range words {
		parts[i] = regexp.QuoteMeta(w)
		if w == wildcard {
			parts[i] = wildcardPattern
		}
	}
	re, err := regexp.Compile(`(?:^| )` + strings.Join(parts, " ") + `(?: |$)`)
	if err != nil {
		return nil, fmt.Errorf("compile: %w", err)
	}
	return re, nil
}

// identify returns the sorted SPDX identifiers whose text occurs in text, and
// the sorted identifiers of the forbidden licences that it mentions.
func (m *matcher) identify(text string) (ids, forbidden []string) {
	norm := normalise(text)
	for _, t := range m.templates {
		if t.re.MatchString(norm) {
			ids = append(ids, t.id)
		}
	}
	for _, mk := range m.markers {
		if strings.Contains(" "+norm+" ", " "+mk.phrase+" ") {
			forbidden = append(forbidden, mk.id)
		}
	}
	return sortedUnique(ids), sortedUnique(forbidden)
}

func sortedUnique(in []string) []string {
	slices.Sort(in)
	return slices.Compact(in)
}
