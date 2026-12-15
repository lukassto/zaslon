package shell

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// errPSSyntax is returned for a PowerShell string the reader cannot follow:
// an open quote, bracket or block, or nesting past the depth limit.
var errPSSyntax = errors.New("powershell string cannot be read")

// psParser reads a PowerShell command string and writes the shell line it is
// read as. It knows the parts of the grammar that decide what runs:
// statements, pipelines, quoting, variables, subexpressions, script blocks,
// method calls and redirections. Everything else is kept as a value. It never
// runs anything and never resolves a value, the analysis does that.
type psParser struct {
	t     *winTables
	src   string
	pos   int
	depth int
	max   int
}

func (p *psParser) eof() bool { return p.pos >= len(p.src) }

func (p *psParser) peek() byte {
	if p.eof() {
		return 0
	}
	return p.src[p.pos]
}

func (p *psParser) peekAt(off int) byte {
	if p.pos+off >= len(p.src) {
		return 0
	}
	return p.src[p.pos+off]
}

func (p *psParser) has(s string) bool { return strings.HasPrefix(p.src[p.pos:], s) }

// enter guards the recursion of nested statements and expressions.
func (p *psParser) enter() error {
	p.depth++
	if p.depth > p.max {
		return errPSSyntax
	}
	return nil
}

func (p *psParser) leave() { p.depth-- }

// skipBlank skips spaces, tabs, line continuations and comments, but not the
// end of a line, which ends a statement.
func (p *psParser) skipBlank() error {
	for !p.eof() {
		n, err := p.blankLen()
		if err != nil || n == 0 {
			return err
		}
		p.pos += n
	}
	return nil
}

// blankLen returns the length of the blank or comment at pos, 0 for none.
func (p *psParser) blankLen() (int, error) {
	switch {
	case p.peek() == ' ' || p.peek() == '\t' || p.peek() == '\f':
		return 1, nil
	case p.has("`\r\n"):
		return 3, nil
	case p.has("`\n"):
		return 2, nil
	case p.has("<#"):
		end := strings.Index(p.src[p.pos+2:], "#>")
		if end < 0 {
			return 0, errPSSyntax
		}
		return end + 4, nil
	case p.peek() == '#':
		end := strings.IndexByte(p.src[p.pos:], '\n')
		if end < 0 {
			end = len(p.src) - p.pos
		}
		return end, nil
	}
	return 0, nil
}

// skipSeparators skips blanks, line ends and semicolons between statements.
func (p *psParser) skipSeparators() error {
	for {
		if err := p.skipBlank(); err != nil {
			return err
		}
		if c := p.peek(); c != '\n' && c != '\r' && c != ';' {
			return nil
		}
		p.pos++
	}
}

// atStatementEnd reports whether the statement ends here.
func (p *psParser) atStatementEnd() bool {
	switch p.peek() {
	case 0, '\n', '\r', ';', '|', ')', '}':
		return true
	case '&':
		return true
	}
	return false
}

// isWordEnd reports whether a word in argument mode ends at c.
func isWordEnd(c byte) bool {
	return c == 0 || strings.IndexByte(" \t\f\r\n;|&(){},<>", c) >= 0
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '-' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80
}

// single reads a single-quoted string after its opening quote. Two quotes
// stand for one.
func (p *psParser) single(w *bashWord) error {
	var sb strings.Builder
	for !p.eof() {
		c := p.peek()
		p.pos++
		if c != '\'' {
			sb.WriteByte(c)
			continue
		}
		if p.peek() == '\'' {
			sb.WriteByte('\'')
			p.pos++
			continue
		}
		w.literal(sb.String())
		return nil
	}
	return errPSSyntax
}

// double reads a double-quoted string after its opening quote: backtick
// escapes, variables and subexpressions expand, the rest is literal. An
// escape keeps the escaped letter: a tab or a new line in the line would only
// make the analysis see characters that hide text.
func (p *psParser) double(w *bashWord) error {
	var sb strings.Builder
	for !p.eof() {
		c := p.peek()
		switch {
		case c == '"' && p.peekAt(1) != '"':
			p.pos++
			w.literal(sb.String())
			return nil
		case p.escapeAhead():
			sb.WriteByte(p.src[p.pos+1])
			p.pos += 2
		case c == '$' && p.startsVariable():
			if err := p.stringVariable(w, &sb); err != nil {
				return err
			}
		default:
			sb.WriteByte(c)
			p.pos++
		}
	}
	return errPSSyntax
}

// escapeAhead reports a doubled quote or a backtick escape in a string.
func (p *psParser) escapeAhead() bool {
	c := p.peek()
	return c == '"' || c == '`' && p.pos+1 < len(p.src)
}

// stringVariable flushes the text read so far and reads the expansion.
func (p *psParser) stringVariable(w *bashWord, sb *strings.Builder) error {
	w.literal(sb.String())
	sb.Reset()
	return p.dollar(w, true)
}

// startsVariable reports whether the dollar sign at pos starts an expansion.
func (p *psParser) startsVariable() bool {
	c := p.peekAt(1)
	return c == '(' || c == '{' || c == '_' || c == '?' || c == '$' || c == '^' || isIdentByte(c) && c != '-'
}

// dollar reads a variable or a subexpression at pos. In a string, member
// access does not apply.
func (p *psParser) dollar(w *bashWord, inString bool) error {
	p.pos++
	switch p.peek() {
	case '(':
		p.pos++
		inner, err := p.statements(')')
		if err != nil {
			return err
		}
		e := psExpr{stmts: inner, call: len(inner) > 0}
		if !inString {
			if err := p.members(&e); err != nil {
				return err
			}
		}
		w.substitution(e.text())
		return nil
	case '{':
		end := strings.IndexByte(p.src[p.pos:], '}')
		if end < 0 {
			return errPSSyntax
		}
		p.t.psVariable(w, p.src[p.pos+1:p.pos+end])
		p.pos += end + 1
		return nil
	}
	return p.namedVariable(w, inString)
}

// varName reads the name of $name, $scope:name, $_, $? and friends after
// the dollar sign.
func (p *psParser) varName() string {
	start := p.pos
	if c := p.peek(); c == '?' || c == '$' || c == '^' {
		p.pos++
		return p.src[start:p.pos]
	}
	for !p.eof() && (isIdentByte(p.peek()) && p.peek() != '-' || p.peek() == ':' && isIdentByte(p.peekAt(1))) {
		p.pos++
	}
	return p.src[start:p.pos]
}

// namedVariable reads a variable after the dollar sign. Outside a string, a
// method call on it makes the word the output of that call.
func (p *psParser) namedVariable(w *bashWord, inString bool) error {
	name := p.varName()
	if inString {
		p.t.psVariable(w, name)
		return nil
	}
	e := psExpr{}
	if err := p.members(&e); err != nil {
		return err
	}
	if !e.call {
		p.t.psVariable(w, name)
		return nil
	}
	w.substitution(e.text())
	return nil
}

// backtick takes the next character literally, all of its bytes. Before a
// line end it is a line continuation, which ends the word.
func (p *psParser) backtick(w *bashWord) {
	next := p.peekAt(1)
	if next == '\n' || next == '\r' || next == 0 {
		p.pos++
		return
	}
	_, size := utf8.DecodeRuneInString(p.src[p.pos+1:])
	w.literal(p.src[p.pos+1 : p.pos+1+size])
	p.pos += 1 + size
}
