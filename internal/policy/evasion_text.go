package policy

import (
	"regexp"
	"strings"

	"github.com/lukassto/zaslon/internal/decode"
)

// ifsSeparator finds $IFS or ${IFS...} outside quotes that is glued to a
// word, as in cat${IFS}/etc/passwd or rm$IFS-rf$IFS/: the expansion stands in
// for a space, so no pattern that looks for "rm -rf" sees it. The rule words
// are the spellings that start the expansion. A quoted "$IFS", the assignment
// IFS=: and a lone $IFS between spaces are ordinary shell.
func (r *evasionRule) ifsSeparator(u *unit) (string, bool) {
	text := u.call.Command
	var quote byte
	for i := 0; i < len(text); i++ {
		if quote = nextQuote(quote, text[i]); quote != 0 || text[i] == '\'' || text[i] == '"' {
			continue
		}
		if w, ok := r.ifsAt(text, i); ok {
			return w, true
		}
	}
	return "", false
}

// nextQuote tracks the quote state of a scan: it returns the open quote after
// reading c, or 0 when none is open.
func nextQuote(open, c byte) byte {
	switch {
	case open != 0 && c == open:
		return 0
	case open == 0 && (c == '\'' || c == '"'):
		return c
	default:
		return open
	}
}

// ifsAt reports an IFS expansion that starts at i and is glued to a word.
func (r *evasionRule) ifsAt(text string, i int) (string, bool) {
	for _, w := range r.words {
		if !strings.HasPrefix(text[i:], w) {
			continue
		}
		if end, ok := expansionEnd(text, i, w); ok && glued(text, i, end) {
			return w, true
		}
	}
	return "", false
}

// expansionEnd returns the index after the expansion that the word w starts
// at index i. The braced spelling ends at its closing brace. The plain spelling
// ends after the name, and is not an expansion of IFS when more name
// characters follow, as in $IFSX.
func expansionEnd(text string, i int, w string) (int, bool) {
	end := i + len(w)
	if strings.HasSuffix(w, "{IFS") || strings.Contains(w, "{") {
		closing := strings.IndexByte(text[end:], '}')
		if closing < 0 {
			return 0, false
		}
		return end + closing + 1, true
	}
	return end, end >= len(text) || !nameByte(text[end])
}

func nameByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

// glued reports a word character, a slash or another expansion right before
// start or right after end.
func glued(text string, start, end int) bool {
	if start > 0 && gluesTo(text[start-1]) {
		return true
	}
	return end < len(text) && gluesTo(text[end])
}

func gluesTo(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("_./~$-", c) >= 0
}

// forkBomb finds a function whose body pipes the function into itself and
// puts the pipe in the background, whatever the function is called: the
// textbook :(){ :|:& };: and its renamed forms. The pattern in the rule data
// finds the "name(){" header, the body is read up to its closing brace.
func (r *evasionRule) forkBomb(u *unit) (string, bool) {
	text := u.call.Command
	for _, re := range r.pats {
		for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
			name := text[m[2]:m[3]]
			body := text[m[1]:]
			if end := strings.IndexByte(body, '}'); end >= 0 {
				body = body[:end]
			}
			if pipesIntoItself(body, name) {
				return name, true
			}
		}
	}
	return "", false
}

// pipesIntoItself reports "name | name" followed later by a background "&".
func pipesIntoItself(body, name string) bool {
	re := regexp.MustCompile(regexp.QuoteMeta(name) + `\s*\|\s*` + regexp.QuoteMeta(name))
	loc := re.FindStringIndex(body)
	return loc != nil && strings.Contains(body[loc[1]:], "&")
}

// hiddenCharacters denies a command that carries direction-changing
// characters (the rule words) or characters the decoder strips as invisible.
// Such text reads differently to a person than it runs.
func (r *evasionRule) hiddenCharacters(u *unit) (string, bool) {
	text := u.call.Command
	if !hasNonASCII(text) {
		return "", false
	}
	if containsAnyWord(text, r.words) {
		return "direction-changing characters", true
	}
	dec, err := r.deco.get()
	if err != nil {
		return "unreadable character data", true
	}
	hit := false
	dec.Walk(text, func(v decode.Variant) bool {
		if len(v.Codecs) > 0 && v.Codecs[0] == "invisible" {
			hit = true
		}
		return hit
	})
	return "invisible characters", hit
}

func hasNonASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return true
		}
	}
	return false
}
