package update

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Summary is what a person wants to know about release notes: what is new and
// what was fixed, one plain line each.
type Summary struct {
	New   []string
	Fixed []string
}

// Empty reports whether the notes held no entry.
func (s Summary) Empty() bool { return len(s.New) == 0 && len(s.Fixed) == 0 }

var (
	// refLink is a link in parentheses, such as an issue or commit reference.
	refLink = regexp.MustCompile(`\s*\(\s*\[[^\]]*\]\([^)]*\)\s*\)`)
	// mdLink keeps the text of a link and drops the address.
	mdLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	// bareRef is a plain issue number or commit hash in parentheses.
	bareRef = regexp.MustCompile(`\s*\((?:#\d+|[0-9a-f]{7,40})\)`)
	bareURL = regexp.MustCompile(`https?://\S+`)
	// scopeLead is the **scope:** that opens a conventional commit entry.
	scopeLead = regexp.MustCompile(`^\*\*([^*]+?):\*\*\s*`)
)

// SummarizeNotes reads release notes in the shape the release tool writes
// them: "### Section" headings and "* entry" bullets. Entries of other
// sections are ignored. The result is plain text without markdown, links or
// commit hashes.
func SummarizeNotes(notes string, n Notes) Summary {
	var s Summary
	var into *[]string
	for _, line := range strings.Split(notes, "\n") {
		line = strings.TrimSpace(line)
		if title, ok := heading(line); ok {
			into = nil
			switch {
			case slices.Contains(n.NewSections, title):
				into = &s.New
			case slices.Contains(n.FixedSections, title):
				into = &s.Fixed
			}
			continue
		}
		if into == nil {
			continue
		}
		if item, ok := bullet(line); ok {
			if e := cleanEntry(item, n.Acronyms); e != "" {
				*into = append(*into, e)
			}
		}
	}
	return s
}

func heading(line string) (string, bool) {
	t := strings.TrimLeft(line, "#")
	if t == line || !strings.HasPrefix(t, " ") {
		return "", false
	}
	return strings.TrimSpace(t), true
}

func bullet(line string) (string, bool) {
	for _, p := range []string{"* ", "- "} {
		if rest, ok := strings.CutPrefix(line, p); ok {
			return rest, true
		}
	}
	return "", false
}

// cleanEntry turns one bullet into a plain line: "**popup:** text" becomes
// "Popup: text", links keep their text, references and hashes go away.
func cleanEntry(item string, acronyms []string) string {
	scope := ""
	if m := scopeLead.FindStringSubmatch(item); m != nil {
		scope = m[1]
		item = item[len(m[0]):]
	}
	item = refLink.ReplaceAllString(item, "")
	item = mdLink.ReplaceAllString(item, "$1")
	item = bareRef.ReplaceAllString(item, "")
	item = bareURL.ReplaceAllString(item, "")
	item = strings.NewReplacer("**", "", "`", "").Replace(item)
	item = strings.Join(strings.Fields(item), " ")
	if scope != "" {
		scope = capitalise(strings.TrimSpace(scope), acronyms)
		if item == "" {
			return scope
		}
		return scope + ": " + item
	}
	return item
}

// capitalise writes a scope with a capital first letter, or all in capitals
// when it is one of the acronyms.
func capitalise(scope string, acronyms []string) string {
	if slices.Contains(acronyms, strings.ToLower(scope)) {
		return strings.ToUpper(scope)
	}
	return upperFirst(scope)
}

func upperFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

// ellipsize cuts s to width runes and ends it with the ellipsis when it was cut.
func ellipsize(s string, width int, ellipsis string) string {
	if width <= 0 || utf8.RuneCountInString(s) <= width {
		return s
	}
	keep := width - utf8.RuneCountInString(ellipsis)
	if keep < 0 {
		keep = 0
	}
	return string([]rune(s)[:keep]) + ellipsis
}
