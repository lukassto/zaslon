package shell

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// errWinNotText is returned for a command string that is not valid UTF-8. No
// shell line can stand for bytes that are not text, so the call is unparseable
// and the guard asks.
var errWinNotText = errors.New("command string is not valid UTF-8")

// errCmdUnsupported is returned for a cmd.exe string with a construct the
// reader does not follow: a parenthesised block or a statement such as if,
// for and goto. The caller treats the string as not known in advance.
var errCmdUnsupported = errors.New("cmd string has a construct that is not followed")

// cmdWord is one word of a cmd.exe statement.
type cmdWord struct {
	bw *bashWord
	// low is the word as written, lower case.
	low string
	// quoted is set when the word starts with a quote.
	quoted bool
}

// cmdLexer reads a cmd.exe command string: words, double quotes, the caret
// escape, %VAR% expansion, the operators & && || | and redirections. It writes
// the shell line the string is read as.
type cmdLexer struct {
	t       *winTables
	src     string
	pos     int
	out     strings.Builder
	words   []cmdWord
	redirs  []string
	pending string
	word    *bashWord
	lit     strings.Builder
	low     strings.Builder
	quoted  bool
	inQuote bool
}

// translateCmd reads a cmd.exe command string and returns the shell line it
// is read as.
func translateCmd(t *winTables, src string) (string, error) {
	if !utf8.ValidString(src) {
		return "", errWinNotText
	}
	l := &cmdLexer{t: t, src: src}
	for !l.eof() {
		if err := l.step(); err != nil {
			return "", err
		}
	}
	if l.inQuote {
		l.inQuote = false
	}
	if err := l.endStatement(""); err != nil {
		return "", err
	}
	return l.out.String(), nil
}

func (l *cmdLexer) eof() bool { return l.pos >= len(l.src) }

func (l *cmdLexer) next() byte {
	if l.pos+1 >= len(l.src) {
		return 0
	}
	return l.src[l.pos+1]
}

// step reads one character, or an operator or expansion that starts there.
func (l *cmdLexer) step() error {
	c := l.src[l.pos]
	if l.inQuote {
		return l.quotedStep(c)
	}
	switch c {
	case '"':
		l.startWord(true)
		l.inQuote = true
		l.pos++
	case '^':
		l.caret()
	case ' ', '\t', '\r', '\n':
		l.pos++
		return l.endWord()
	case '&', '|':
		return l.operator()
	case '>', '<':
		return l.redirect()
	case '(', ')':
		return errCmdUnsupported
	case '%', '*', '?':
		l.expansion(c)
	default:
		l.char(c)
		l.pos++
	}
	return nil
}

// expansion reads a variable reference or a wildcard.
func (l *cmdLexer) expansion(c byte) {
	if c == '%' {
		l.percent()
		return
	}
	l.globChar(c)
}

// caret takes the next character literally.
func (l *cmdLexer) caret() {
	if l.next() != 0 {
		l.char(l.next())
	}
	l.pos += 2
}

// globChar appends a wildcard that the built-in expands.
func (l *cmdLexer) globChar(c byte) {
	l.startWord(false)
	l.flushLit()
	l.word.glob(c)
	l.low.WriteByte(c)
	l.pos++
}

func (l *cmdLexer) quotedStep(c byte) error {
	switch c {
	case '"':
		l.inQuote = false
		l.pos++
	case '%':
		l.percent()
	default:
		l.char(c)
		l.pos++
	}
	return nil
}

func (l *cmdLexer) startWord(quoted bool) {
	if l.word == nil {
		l.word = newBashWord()
		l.quoted = quoted
	}
}

func (l *cmdLexer) char(c byte) {
	l.startWord(false)
	l.lit.WriteByte(c)
	l.low.WriteString(strings.ToLower(string(c)))
}

func (l *cmdLexer) flushLit() {
	if l.lit.Len() > 0 {
		l.word.literal(l.lit.String())
		l.lit.Reset()
	}
}

// percent reads %NAME%, or %1 and %~dp0 (a batch argument, not known), or a
// percent sign that starts nothing.
func (l *cmdLexer) percent() {
	n := l.next()
	if isDigit(n) || n == '~' || n == '*' {
		l.startWord(false)
		l.flushLit()
		l.word.variable("WINDOWS_VAR")
		l.pos += 2
		return
	}
	end := strings.IndexByte(l.src[l.pos+1:], '%')
	if end <= 0 || strings.ContainsAny(l.src[l.pos+1:l.pos+1+end], " \t\"") {
		l.char('%')
		l.pos++
		return
	}
	l.startWord(false)
	l.flushLit()
	l.t.envVar(l.word, l.src[l.pos+1:l.pos+1+end])
	l.low.WriteString("%var%")
	l.pos += end + 2
}

// endWord finishes the word being read. A word after a redirection operator
// is its target.
func (l *cmdLexer) endWord() error {
	if l.word == nil {
		return nil
	}
	l.flushLit()
	w := cmdWord{bw: l.word, low: l.low.String(), quoted: l.quoted}
	l.word = nil
	l.low.Reset()
	if l.pending != "" {
		target := w.bw.String()
		if w.low == "nul" {
			target = "/dev/null"
		}
		l.redirs = append(l.redirs, l.pending+target)
		l.pending = ""
		return nil
	}
	l.words = append(l.words, w)
	return nil
}

// operator reads & && || or |. A single & runs commands one after the other.
func (l *cmdLexer) operator() error {
	if err := l.endWord(); err != nil {
		return err
	}
	op := l.src[l.pos : l.pos+1]
	if l.next() == l.src[l.pos] {
		op += op
	}
	l.pos += len(op)
	if op == "&" {
		op = ";"
	}
	return l.endStatement(" " + op + " ")
}

// redirect reads > >> < and 2>&1.
func (l *cmdLexer) redirect() error {
	fd := l.takeFD()
	if err := l.endWord(); err != nil {
		return err
	}
	op := l.src[l.pos : l.pos+1]
	l.pos++
	if op == ">" && !l.eof() && l.src[l.pos] == '>' {
		op = ">>"
		l.pos++
	}
	if !l.eof() && l.src[l.pos] == '&' && isDigit(l.next()) {
		// cmd.exe accepts 2>>&1 and duplicates the handle exactly like 2>&1,
		// while the translated line has no >>& form.
		if op == ">>" {
			op = ">"
		}
		l.redirs = append(l.redirs, fd+op+"&"+string(l.next()))
		l.pos += 2
		return nil
	}
	l.pending = fd + op
	return nil
}

// takeFD returns a single digit word just before a redirection operator,
// which is its file descriptor, and drops it from the words.
func (l *cmdLexer) takeFD() string {
	if l.word == nil || l.quoted || l.lit.Len() != 1 {
		return ""
	}
	fd := l.low.String()
	if fd != "1" && fd != "2" {
		return ""
	}
	l.word = nil
	l.lit.Reset()
	l.low.Reset()
	return fd
}

// endStatement writes the statement read so far, then sep.
func (l *cmdLexer) endStatement(sep string) error {
	if err := l.endWord(); err != nil {
		return err
	}
	if l.pending != "" {
		return errPSSyntax
	}
	text, err := l.t.cmdStatement(l.words, l.redirs)
	if err != nil {
		return err
	}
	l.out.WriteString(text + sep)
	l.words, l.redirs = nil, nil
	return nil
}

// cmdStatement writes one statement. call and start run the rest of the
// statement as a command; built-ins with a shell equivalent are rewritten.
func (t *winTables) cmdStatement(words []cmdWord, redirs []string) (string, error) {
	for len(words) > 0 {
		first := words[0].low
		if t.cmdUnsupp[first] {
			return "", errCmdUnsupported
		}
		if t.cmdPrefixes[first] {
			words = words[1:]
			continue
		}
		if first != t.cmdStart {
			break
		}
		words = startCommand(words[1:])
	}
	if len(words) == 0 {
		return joinWords(":", redirs), nil
	}
	var out []string
	if m, ok := t.cmdCommands[words[0].low]; ok {
		out = m.apply(words[1:])
	} else {
		out = append(out, commandWord(words[0].bw.String()))
		for _, w := range words[1:] {
			out = append(out, w.bw.String())
		}
	}
	return joinWords(strings.Join(out, " "), redirs), nil
}

// startCommand skips the switches of start (/d takes a directory) and its
// optional window title, the first quoted word.
func startCommand(words []cmdWord) []cmdWord {
	title := false
	for len(words) > 0 {
		switch {
		case words[0].quoted && !title:
			title = true
		case cmdSwitch(words[0]):
			if words[0].low == "/d" && len(words) > 1 {
				words = words[1:]
			}
		default:
			return words
		}
		words = words[1:]
	}
	return words
}

// cmdSwitch reports whether a word is a switch such as /s or /a:h. A longer
// word that starts with a slash is a path.
func cmdSwitch(w cmdWord) bool {
	s := w.low
	if w.quoted || len(s) < 2 || s[0] != '/' || s[1] == '/' {
		return false
	}
	return len(s) == 2 || s[2] == ':' || len(s) <= 5 && !strings.ContainsAny(s[1:], "/.\\")
}

// apply rewrites a built-in as its shell command: listed switches become
// flags, other switches are left out, every other word is an operand.
func (m cmdCommandMap) apply(args []cmdWord) []string {
	as := m.as
	var flags, ops []string
	for _, w := range args {
		if !cmdSwitch(w) {
			ops = append(ops, w.bw.String())
			continue
		}
		if a, ok := m.asWith[w.low]; ok {
			as = a
		}
		if f := m.switches[w.low]; f != "" && !strings.Contains(" "+strings.Join(flags, " ")+" ", " "+f+" ") {
			flags = append(flags, f)
		}
	}
	out := append([]string{as}, flags...)
	return append(out, ops...)
}
