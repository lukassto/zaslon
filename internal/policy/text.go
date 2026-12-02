package policy

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// segment is a literal run or a placeholder name of a template.
type segment struct {
	lit  string
	name string
}

// Template is a text with {name} placeholders. Every value goes through
// [sanitize] when it is filled in, so text that an agent controls (a file
// name, a host) cannot carry control characters or unbounded length into a
// reason shown to a person.
type Template struct {
	segs []segment
}

// parseTemplate splits raw into segments and checks every placeholder against
// the names the rule type provides.
func parseTemplate(raw string, allowed []string) (Template, error) {
	var t Template
	rest := raw
	for rest != "" {
		open := strings.IndexByte(rest, '{')
		if open < 0 {
			t.segs = append(t.segs, segment{lit: rest})
			break
		}
		if open > 0 {
			t.segs = append(t.segs, segment{lit: rest[:open]})
		}
		end := strings.IndexByte(rest[open:], '}')
		if end < 0 {
			return Template{}, fmt.Errorf("policy: unclosed placeholder in %q", raw)
		}
		name := rest[open+1 : open+end]
		if !containsString(allowed, name) {
			return Template{}, fmt.Errorf("policy: placeholder {%s} is not provided here (allowed: %s)",
				name, strings.Join(allowed, ", "))
		}
		t.segs = append(t.segs, segment{name: name})
		rest = rest[open+end+1:]
	}
	return t, nil
}

// render fills the placeholders. get returns the raw value of a name.
func (t Template) render(get func(string) string, maxValue int) string {
	var b strings.Builder
	for _, s := range t.segs {
		if s.name == "" {
			b.WriteString(s.lit)
			continue
		}
		b.WriteString(sanitize(get(s.name), maxValue))
	}
	return b.String()
}

// sanitize makes a value safe to show: control, format and invisible runes
// become "?", and the value is cut to max bytes on a rune boundary.
func sanitize(s string, maxBytes int) string {
	if s == "" {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if b.Len() >= maxBytes {
			b.WriteString("...")
			break
		}
		if r == utf8.RuneError || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.IsSpace(r) && r != ' ' {
			r = '?'
		}
		b.WriteRune(r)
	}
	return b.String()
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
