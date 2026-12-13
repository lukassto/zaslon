package shell

import (
	"regexp"
	"strings"
)

// maskLang describes the lexical rules of one language and masks its code. It
// is loaded from interpreters.yml, see [maskEntry].
//
// Masking replaces the text of string literals and comments by spaces, so that
// a rule that looks for a call (os.system, eval, urlopen) does not fire on a
// word that only appears in a string or a comment. The result has the same
// length as the code, keeps every newline and keeps the quote characters.
//
// The tokenizer is conservative. It reports ok false, and the caller then
// judges the unmasked code as before, when a string or comment is not closed
// or when the code uses a construct that it cannot tokenize safely (regular
// expression literals, heredocs, quote-like operators, pod). A string that may
// hold code (f-string braces, #{...}, @{...}, backtick commands, template
// literals) is kept as written, because the code inside it is a call.
type maskLang struct {
	on            bool
	lineComments  []string
	blockComments [][2]string
	multiline     bool
	triple        bool
	backtick      bool
	regexSlash    string
	interpolation []interpolation
	bail          *regexp.Regexp
}

// interpolation says which strings may hold code.
type interpolation struct {
	quotes  string
	prefix  string
	markers []string
}

// holdsCode reports whether the body of a string with the given prefix letters
// and quote may hold code.
func (l *maskLang) holdsCode(prefix string, q byte, body string) bool {
	for _, in := range l.interpolation {
		if !strings.ContainsRune(in.quotes, rune(q)) {
			continue
		}
		if in.prefix != "" && !strings.ContainsAny(prefix, in.prefix) {
			continue
		}
		for _, m := range in.markers {
			if strings.Contains(body, m) {
				return true
			}
		}
	}
	return false
}

// mask masks code. It returns false when the code cannot be tokenized.
func (l *maskLang) mask(code string) (string, bool) {
	if !l.on || l.bail != nil && l.bail.MatchString(code) {
		return "", false
	}
	m := masker{lang: l, src: code, out: []byte(code)}
	if !m.run() {
		return "", false
	}
	return string(m.out), true
}

type masker struct {
	lang *maskLang
	src  string
	out  []byte
	i    int
}

// run tokenizes the whole code. It returns false when the code cannot be
// tokenized.
func (m *masker) run() bool {
	for m.i < len(m.src) {
		if !m.step() {
			return false
		}
	}
	return true
}

func (m *masker) step() bool {
	c := m.src[m.i]
	rest := m.src[m.i:]
	switch {
	case m.startsComment(rest):
		return m.comment(rest)
	case c == '\'' || c == '"':
		return m.str(c)
	case c == '`' && m.lang.backtick:
		return m.backtick()
	case c == '/' && m.lang.regexSlash != "" && m.regexHere():
		return false
	}
	m.i++
	return true
}

func (m *masker) startsComment(rest string) bool {
	for _, p := range m.lang.lineComments {
		if strings.HasPrefix(rest, p) {
			return true
		}
	}
	for _, p := range m.lang.blockComments {
		if strings.HasPrefix(rest, p[0]) {
			return true
		}
	}
	return false
}

// comment masks the comment at the cursor.
func (m *masker) comment(rest string) bool {
	end := -1
	for _, p := range m.lang.blockComments {
		if strings.HasPrefix(rest, p[0]) {
			k := strings.Index(rest[len(p[0]):], p[1])
			if k < 0 {
				return false
			}
			end = len(p[0]) + k + len(p[1])
		}
	}
	if end < 0 {
		end = strings.IndexByte(rest, '\n')
		if end < 0 {
			end = len(rest)
		}
	}
	m.blank(m.i, m.i+end)
	m.i += end
	return true
}

// str masks the string whose opening quote is at the cursor.
func (m *masker) str(q byte) bool {
	open := 1
	if m.lang.triple && strings.HasPrefix(m.src[m.i:], strings.Repeat(string(q), 3)) {
		open = 3
	}
	start := m.i + open
	end := m.findClose(start, q, open)
	if end < 0 {
		return false
	}
	body := m.src[start:end]
	if !m.lang.holdsCode(m.prefix(), q, body) {
		m.blank(start, end)
	}
	m.i = end + open
	return true
}

// findClose returns the index of the closing quote, or -1.
func (m *masker) findClose(start int, q byte, open int) int {
	for j := start; j < len(m.src); j++ {
		switch c := m.src[j]; {
		case c == '\\':
			j++
		case c == q && (open == 1 || strings.HasPrefix(m.src[j:], strings.Repeat(string(q), 3))):
			return j
		case c == '\n' && open == 1 && !m.lang.multiline:
			return -1
		}
	}
	return -1
}

// prefix returns the letters directly in front of the quote at the cursor
// (r, b, f, u in Python), at most two.
func (m *masker) prefix() string {
	j := m.i
	for j > 0 && m.i-j < 3 && isWordByte(m.src[j-1]) {
		j--
	}
	if j > 0 && isWordByte(m.src[j-1]) {
		return ""
	}
	return m.src[j:m.i]
}

// backtick keeps a backtick command or template as written. A template that
// has a substitution is not tokenized.
func (m *masker) backtick() bool {
	for j := m.i + 1; j < len(m.src); j++ {
		switch m.src[j] {
		case '\\':
			j++
		case '`':
			m.i = j + 1
			return true
		case '$':
			if j+1 < len(m.src) && m.src[j+1] == '{' {
				return false
			}
		}
	}
	return false
}

// regexHere reports whether the slash at the cursor may open a regular
// expression literal, which the tokenizer cannot skip safely.
func (m *masker) regexHere() bool {
	if m.lang.regexSlash == "any" {
		return true
	}
	j := m.i
	for j > 0 && (m.src[j-1] == ' ' || m.src[j-1] == '\t' || m.src[j-1] == '\n') {
		j--
	}
	if j == 0 {
		return true
	}
	if strings.IndexByte("(,=:[!&|?{};+-*%<>~^", m.src[j-1]) >= 0 {
		return true
	}
	return regexKeyword(m.src[:j])
}

// regexKeyword reports whether the text ends in a word after which an
// expression, and so a regular expression literal, may start.
func regexKeyword(before string) bool {
	k := len(before)
	for k > 0 && isWordByte(before[k-1]) {
		k--
	}
	switch before[k:] {
	case "return", "typeof", "case", "in", "of", "delete", "void", "throw", "new", "else", "do", "yield", "await":
		return true
	}
	return false
}

// blank replaces src[from:to] by spaces and keeps newlines.
func (m *masker) blank(from, to int) {
	for k := from; k < to; k++ {
		if m.out[k] != '\n' {
			m.out[k] = ' '
		}
	}
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
