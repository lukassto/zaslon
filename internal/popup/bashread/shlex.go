package bashread

import (
	"errors"
	"strings"
)

// ErrShlex is returned when a command has an unclosed quote or a dangling escape.
var ErrShlex = errors.New("cannot split the command into words")

const (
	shlexSpace = " \t\r\n"
)

// Split splits text into words the way a POSIX shell word split does, for
// reading only: quotes group, a backslash escapes (inside double quotes only
// before a quote or a backslash), and with comments a "#" ends the line.
// It follows Python's shlex.split, which the popup's reference behaviour is
// defined by, including its habit of ending a word at a "#" in the middle.
func Split(text string, comments bool) ([]string, error) {
	sp := &splitter{text: text, comments: comments}
	for sp.i < len(text) {
		if err := sp.step(); err != nil {
			return nil, err
		}
		sp.i++
	}
	sp.flush()
	return sp.words, nil
}

// splitter is the state of Split.
type splitter struct {
	text          string
	comments      bool
	i             int
	words         []string
	tok           strings.Builder
	inTok, quoted bool
}

func (sp *splitter) flush() {
	if sp.inTok || sp.quoted {
		sp.words = append(sp.words, sp.tok.String())
	}
	sp.tok.Reset()
	sp.inTok, sp.quoted = false, false
}

// step handles the byte at sp.i and leaves sp.i on the last byte it used.
func (sp *splitter) step() error {
	c := sp.text[sp.i]
	switch {
	case strings.IndexByte(shlexSpace, c) >= 0:
		sp.flush()
	case sp.comments && c == '#':
		sp.skipComment()
	case c == '\'' || c == '"':
		return sp.quote()
	case c == '\\':
		return sp.escape()
	default:
		sp.tok.WriteByte(c)
		sp.inTok = true
	}
	return nil
}

// readQuoted reads the quoted part that opens at start into tok and returns
// the index of its closing quote.
func readQuoted(text string, start int, tok *strings.Builder) (int, error) {
	quote := text[start]
	for i := start + 1; i < len(text); i++ {
		c := text[i]
		switch {
		case c == quote:
			return i, nil
		case c == '\\' && quote == '"':
			if i+1 >= len(text) {
				return 0, ErrShlex
			}
			next := text[i+1]
			if next != '"' && next != '\\' {
				tok.WriteByte(c)
			}
			tok.WriteByte(next)
			i++
		default:
			tok.WriteByte(c)
		}
	}
	return 0, ErrShlex
}

// skipComment moves to the end of the line and ends the word.
func (sp *splitter) skipComment() {
	for sp.i < len(sp.text) && sp.text[sp.i] != '\n' {
		sp.i++
	}
	sp.flush()
}

// quote reads a quoted part into the word.
func (sp *splitter) quote() error {
	end, err := readQuoted(sp.text, sp.i, &sp.tok)
	if err != nil {
		return err
	}
	sp.i, sp.inTok, sp.quoted = end, true, true
	return nil
}

// escape takes the byte after a backslash literally.
func (sp *splitter) escape() error {
	if sp.i+1 >= len(sp.text) {
		return ErrShlex
	}
	sp.i++
	sp.tok.WriteByte(sp.text[sp.i])
	sp.inTok = true
	return nil
}
