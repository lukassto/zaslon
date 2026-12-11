package shell

import "strings"

// sedFile is a file name that a sed script reads or writes.
type sedFile struct {
	path string
	// dyn is set when the script came from an expansion and the name holds one.
	dyn bool
}

// sedFindings is what a sed script does besides editing its input.
type sedFindings struct {
	// execs are the shell commands of the e command.
	execs []string
	// writes are the files of w, W and the w flag of s. reads are the files of r and R.
	writes, reads []sedFile
	// runsPattern is set for the e command without a command and for the e flag
	// of s: they run the text of the pattern space, which is not known.
	runsPattern bool
	// unreadable is set when the script does not parse. A script GNU sed would
	// reject is not run by sed, but one this parser does not know must not pass.
	unreadable bool
}

// sedArg says what follows the letter of a sed command.
type sedArg uint8

const (
	sedNone    sedArg = iota // =, d, D, g, G, h, H, n, N, p, P, x, z, F
	sedCount                 // l, L, q, Q: an optional number
	sedLabel                 // b, t, T and the label definition
	sedText                  // a, i, c: text up to an unescaped newline
	sedRead                  // r, R: a file name up to the end of the line
	sedWrite                 // w, W: a file name up to the end of the line
	sedExec                  // e: a shell command up to the end of the line
	sedSubst                 // s
	sedTrans                 // y
	sedOpen                  // {
	sedClose                 // }
	sedComment               // #
)

// sedArgOf returns what follows the command letter (sed.info, "sed scripts").
func sedArgOf(letter byte) (sedArg, bool) {
	table := []struct {
		letters string
		kind    sedArg
	}{
		{"=dDgGhHnNpPxzF", sedNone},
		{"lLqQ", sedCount},
		{"btT:", sedLabel},
		{"aic", sedText},
		{"rR", sedRead},
		{"wW", sedWrite},
		{"e", sedExec},
		{"s", sedSubst},
		{"y", sedTrans},
		{"{", sedOpen},
		{"}", sedClose},
		{"#", sedComment},
	}
	for _, e := range table {
		if strings.IndexByte(e.letters, letter) >= 0 {
			return e.kind, true
		}
	}
	return 0, false
}

// sedParser reads one script. It follows the grammar of GNU sed far enough to
// find the commands that run programs and write or read files, and gives up
// on anything it does not know.
type sedParser struct {
	src string
	pos int
	// dyn is set when the script text holds an unresolved expansion.
	dyn bool
	out sedFindings
}

// scanSed reads a sed script. dyn says that the text holds an expansion that
// was not resolved: such text is fine in a regular expression, a replacement
// or a text, but not where it could be a command, an address or a flag.
func scanSed(script string, dyn bool) sedFindings {
	p := &sedParser{src: script, dyn: dyn}
	for p.skipSeparators(); p.pos < len(p.src); p.skipSeparators() {
		if !p.command() {
			p.out.unreadable = true
			break
		}
	}
	return p.out
}

func (p *sedParser) peek() byte {
	if p.pos < len(p.src) {
		return p.src[p.pos]
	}
	return 0
}

func (p *sedParser) skipBlanks() {
	for p.pos < len(p.src) && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t') {
		p.pos++
	}
}

func (p *sedParser) skipSeparators() {
	for p.pos < len(p.src) && strings.IndexByte(" \t\n;", p.src[p.pos]) >= 0 {
		p.pos++
	}
}

// command reads the addresses, the negation and one command.
func (p *sedParser) command() bool {
	if !p.addresses() {
		return false
	}
	for p.skipBlanks(); p.peek() == '!'; p.skipBlanks() {
		p.pos++
	}
	if p.pos >= len(p.src) {
		return false
	}
	letter := p.src[p.pos]
	kind, ok := sedArgOf(letter)
	if !ok {
		return false
	}
	p.pos++
	return p.argument(letter, kind)
}

// argument reads what follows a command letter and the end of the command.
func (p *sedParser) argument(letter byte, kind sedArg) bool {
	if p.standalone(kind) {
		return true
	}
	switch kind {
	case sedRead, sedWrite:
		return p.fileCommand(kind == sedWrite)
	case sedSubst:
		return p.substitute()
	case sedTrans:
		return p.transliterate()
	case sedLabel:
		p.skipLabel(letter != ':')
	case sedCount:
		p.skipBlanks()
		p.skipDigits()
	case sedNone, sedClose, sedOpen, sedComment, sedText, sedExec:
		// Nothing follows the letter, or standalone read it.
	}
	return p.endCommand()
}

// standalone reads the commands that need no end of command: they end with
// the line, or open a block. It reports whether it read the command.
func (p *sedParser) standalone(kind sedArg) bool {
	switch kind {
	case sedOpen:
	case sedComment:
		p.readLine()
	case sedText:
		p.skipText()
	case sedExec:
		p.execCommand()
	case sedNone, sedCount, sedLabel, sedRead, sedWrite, sedSubst, sedTrans, sedClose:
		return false
	}
	return true
}

// execCommand reads the e command: the rest of the line is shell text, and
// without text the pattern space is run.
func (p *sedParser) execCommand() {
	p.skipBlanks()
	if text := p.readLine(); text == "" {
		p.out.runsPattern = true
	} else {
		p.out.execs = append(p.out.execs, text)
	}
}

// endCommand accepts what may follow a command: a separator, the end of the
// script, a closing brace or a comment.
func (p *sedParser) endCommand() bool {
	p.skipBlanks()
	switch p.peek() {
	case 0:
		return p.pos >= len(p.src)
	case ';', '\n':
		p.pos++
	case '}', '#':
	default:
		return false
	}
	return true
}

func (p *sedParser) skipDigits() {
	for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
		p.pos++
	}
}

// skipLabel reads a label up to white space or a semicolon, and for branches
// also up to a closing brace.
func (p *sedParser) skipLabel(branch bool) {
	p.skipBlanks()
	stop := " \t\n;"
	if branch {
		stop += "}"
	}
	for p.pos < len(p.src) && strings.IndexByte(stop, p.src[p.pos]) < 0 {
		p.pos++
	}
}

// readLine returns the rest of the line without its newline and moves past it.
func (p *sedParser) readLine() string {
	end := strings.IndexByte(p.src[p.pos:], '\n')
	if end < 0 {
		end = len(p.src) - p.pos
	}
	line := p.src[p.pos : p.pos+end]
	p.pos = min(p.pos+end+1, len(p.src))
	return line
}

// skipText moves past the text of a, i and c: an optional backslash and
// newline, then lines up to the first newline without a backslash before it.
func (p *sedParser) skipText() {
	p.skipBlanks()
	if p.peek() == '\\' {
		p.pos++
		p.skipBlanks()
		if p.peek() == '\n' {
			p.pos++
		}
	}
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		p.pos++
		switch c {
		case '\\':
			p.pos = min(p.pos+1, len(p.src))
		case '\n':
			return
		}
	}
}

// fileCommand reads the file name of r, R, w and W.
func (p *sedParser) fileCommand(write bool) bool {
	p.skipBlanks()
	name := p.readLine()
	if name == "" {
		return false
	}
	f := sedFile{path: name, dyn: p.dyn && strings.ContainsAny(name, "$`")}
	if write {
		p.out.writes = append(p.out.writes, f)
	} else {
		p.out.reads = append(p.out.reads, f)
	}
	return true
}

// delimited reads up to the next unescaped delimiter and moves past it.
func (p *sedParser) delimited(delim byte) bool {
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		p.pos++
		switch c {
		case '\\':
			p.pos++
		case delim:
			return true
		}
	}
	return false
}

// delimiter reads the character that separates the parts of s and y.
func (p *sedParser) delimiter() (byte, bool) {
	if p.pos >= len(p.src) || p.src[p.pos] == '\n' || p.src[p.pos] == '\\' {
		return 0, false
	}
	p.pos++
	return p.src[p.pos-1], true
}

func (p *sedParser) transliterate() bool {
	d, ok := p.delimiter()
	return ok && p.delimited(d) && p.delimited(d) && p.endCommand()
}

// substitute reads s/regexp/replacement/flags. The e flag runs the pattern
// space, the w flag writes to the file named by the rest of the line.
func (p *sedParser) substitute() bool {
	d, ok := p.delimiter()
	if !ok || !p.delimited(d) || !p.delimited(d) {
		return false
	}
	for ; p.pos < len(p.src); p.pos++ {
		switch c := p.src[p.pos]; {
		case c == 'e':
			p.out.runsPattern = true
		case c == 'w':
			p.pos++
			return p.fileCommand(true)
		case strings.IndexByte("gpiImM0123456789", c) < 0:
			return p.endCommand()
		}
	}
	return true
}

// addresses reads zero, one or two addresses.
func (p *sedParser) addresses() bool {
	found, ok := p.address(false)
	if !ok {
		return false
	}
	if found && p.peek() == ',' {
		p.pos++
		p.skipBlanks()
		found, ok = p.address(true)
		return ok && found
	}
	return true
}

// address reads one address: a line number, first~step, $, a regular
// expression with its flags, and for the second address +N and ~N. A "$" is
// not accepted in a script with expansions, where it could start one.
func (p *sedParser) address(second bool) (found, ok bool) {
	c := p.peek()
	switch {
	case c >= '0' && c <= '9':
		p.skipDigits()
		p.skipStep()
	case c == '$':
		p.pos++
		return true, !p.dyn
	case c == '/' || c == '\\':
		return true, p.regexAddress()
	case second && (c == '+' || c == '~'):
		p.pos++
		p.skipDigits()
	default:
		return false, true
	}
	return true, true
}

// skipStep moves past the "~step" of first~step.
func (p *sedParser) skipStep() {
	if p.peek() == '~' {
		p.pos++
		p.skipDigits()
	}
}

// regexAddress reads /re/ or \cREc and the flags I and M behind it.
func (p *sedParser) regexAddress() bool {
	d := p.src[p.pos]
	p.pos++
	if d == '\\' {
		var ok bool
		if d, ok = p.delimiter(); !ok {
			return false
		}
	}
	if !p.delimited(d) {
		return false
	}
	for p.peek() == 'I' || p.peek() == 'M' {
		p.pos++
	}
	return true
}
