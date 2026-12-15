package shell

import (
	"strings"
)

// psArg is one word of a PowerShell command.
type psArg struct {
	word string
	// raw is the literal text when the word is static.
	raw    string
	static bool
	// paren holds the statements when the word is one parenthesised
	// pipeline and nothing else.
	paren   []string
	isParen bool
	hoist   []string
}

// param reports whether the word names a parameter.
func (a psArg) param() bool { return a.static && len(a.raw) > 1 && a.raw[0] == '-' }

// psCommand collects the parts of a command while it is read.
type psCommand struct {
	first  psArg
	args   []psArg
	redirs []string
	hoist  []string
}

// command reads a command and its arguments.
func (p *psParser) command() (string, []string, error) {
	first, err := p.arg()
	if err != nil {
		return "", nil, err
	}
	pc := &psCommand{first: first, hoist: first.hoist}
	for {
		if err := p.skipBlank(); err != nil {
			return "", nil, err
		}
		if p.atStatementEnd() {
			text, err := p.emitCommand(pc.first, pc.args, pc.redirs)
			return text, pc.hoist, err
		}
		if err := p.commandItem(pc); err != nil {
			return "", nil, err
		}
	}
}

// commandItem reads one argument or redirection of a command.
func (p *psParser) commandItem(pc *psCommand) error {
	switch {
	case p.redirectAhead():
		r, err := p.redirect()
		pc.redirs = append(pc.redirs, r)
		return err
	case p.peek() == '<':
		return errPSSyntax
	case p.peek() == ',':
		p.pos++
	case p.has("--%"):
		p.pos += 3
		pc.args = append(pc.args, p.verbatim()...)
	default:
		a, err := p.arg()
		pc.args = append(pc.args, a)
		pc.hoist = append(pc.hoist, a.hoist...)
		return err
	}
	return nil
}

// verbatim reads the words after the stop-parsing token, which PowerShell
// passes on as written up to the end of the line or a pipe.
func (p *psParser) verbatim() []psArg {
	start := p.pos
	for !p.eof() && p.peek() != '\n' && p.peek() != '\r' && p.peek() != '|' {
		p.pos++
	}
	fields := strings.Fields(p.src[start:p.pos])
	out := make([]psArg, 0, len(fields))
	for _, f := range fields {
		w := newBashWord()
		w.literal(f)
		out = append(out, psArg{word: w.String(), raw: f, static: true})
	}
	return out
}

// redirect reads a redirection: >, >>, 2>, *>, 2>&1.
func (p *psParser) redirect() (string, error) {
	fd := ""
	if c := p.peek(); c != '>' {
		fd = string(c)
		p.pos++
	}
	op := ">"
	p.pos++
	if p.peek() == '>' {
		op = ">>"
		p.pos++
	}
	if p.peek() == '&' && isDigit(p.peekAt(1)) {
		p.pos += 2
		return fd + op + "&" + p.src[p.pos-1:p.pos], nil
	}
	if fd == "*" {
		fd, op = "", "&"+op
	}
	target, err := p.redirectTarget()
	return fd + op + target, err
}

// redirectTarget reads the file of a redirection. $null discards.
func (p *psParser) redirectTarget() (string, error) {
	if err := p.skipBlank(); err != nil {
		return "", err
	}
	if len(p.src)-p.pos >= 5 && strings.EqualFold(p.src[p.pos:p.pos+5], "$null") && isWordEnd(p.peekAt(5)) {
		p.pos += 5
		return "/dev/null", nil
	}
	if p.atStatementEnd() {
		return "", errPSSyntax
	}
	a, err := p.arg()
	return a.word, err
}

// arg reads one word in argument mode.
func (p *psParser) arg() (psArg, error) {
	w := newBashWord()
	var a psArg
	start := p.pos
	switch {
	case p.peek() == '{':
		var e psExpr
		err := p.block(&e)
		w.literal("{}")
		return psArg{word: w.String(), hoist: e.hoist}, err
	case p.peek() == '(':
		var e psExpr
		if err := p.parenPrimary(&e); err != nil {
			return a, err
		}
		inner := len(e.stmts)
		a.hoist = e.hoist
		a.isParen = isWordEnd(p.peek()) && e.call
		if a.isParen {
			a.paren = e.stmts[:inner]
		}
		w.substitution(e.text())
	}
	for !isWordEnd(p.peek()) {
		if err := p.argPart(w, &a, start); err != nil {
			return a, err
		}
		a.isParen = false
	}
	a.word, a.raw, a.static = w.String(), w.raw.String(), w.static
	return a, nil
}

// argPart reads one part of a word in argument mode.
func (p *psParser) argPart(w *bashWord, a *psArg, start int) error {
	if done, err := p.argQuoted(w, a, start); done {
		return err
	}
	if p.argWildcard(w, start) {
		return nil
	}
	s := p.pos
	p.pos++
	for !p.eof() && !isWordEnd(p.peek()) && strings.IndexByte("'\"$`*?", p.peek()) < 0 {
		p.pos++
	}
	w.literal(p.src[s:p.pos])
	return nil
}

// argQuoted reads a part that starts with a quote, a variable, @ or an escape.
func (p *psParser) argQuoted(w *bashWord, a *psArg, start int) (bool, error) {
	c := p.peek()
	switch {
	case c == '\'':
		p.pos++
		return true, p.single(w)
	case c == '"':
		p.pos++
		return true, p.double(w)
	case c == '$' && p.startsVariable():
		return true, p.dollar(w, false)
	case c == '@' && p.pos == start:
		return true, p.argAt(w, a)
	case c == '`':
		p.backtick(w)
		return true, nil
	}
	return false, nil
}

// argWildcard reads a wildcard or a home directory tilde.
func (p *psParser) argWildcard(w *bashWord, start int) bool {
	c, next := p.peek(), p.peekAt(1)
	switch {
	case c == '*' || c == '?':
		w.glob(c)
	case c == '~' && p.pos == start && (next == '/' || next == '\\' || isWordEnd(next)):
		w.tilde()
	default:
		return false
	}
	p.pos++
	return true
}

// argAt reads a word that starts with @: an array subexpression, a hash
// table or a splatted variable. Any other @ is a literal.
func (p *psParser) argAt(w *bashWord, a *psArg) error {
	var e psExpr
	var err error
	switch next := p.peekAt(1); {
	case next == '(':
		err = p.parenPrimary(&e)
		w.substitution(e.text())
	case next == '{':
		err = p.block(&e)
		w.literal("@{}")
	case isIdentByte(next):
		p.pos++
		return p.namedVariable(w, false)
	default:
		w.literal("@")
		p.pos++
	}
	a.hoist = append(a.hoist, e.hoist...)
	return err
}

// backtick takes the next character literally. Before a line end it is a
// line continuation, which ends the word.
func (p *psParser) backtick(w *bashWord) {
	next := p.peekAt(1)
	if next == '\n' || next == '\r' || next == 0 {
		p.pos++
		return
	}
	w.literal(string(next))
	p.pos += 2
}

// emitCommand writes a command as shell text. Commands that run their
// argument as code and cmdlets with a shell equivalent are rewritten first.
func (p *psParser) emitCommand(first psArg, args []psArg, redirs []string) (string, error) {
	name := ""
	if first.static {
		name = strings.ToLower(first.raw)
	}
	if p.t.psRunners[name] {
		if text, ok, err := p.codeRunner(first, args); ok || err != nil {
			return joinWords(text, redirs), err
		}
	}
	words := []string{first.word}
	if m, ok := p.t.psCommands[name]; ok {
		words = append([]string{m.as}, m.apply(args)...)
	} else {
		for _, a := range args {
			words = append(words, a.word)
		}
	}
	return joinWords(strings.Join(words, " "), redirs), nil
}

// psAbbreviates reports whether short is a prefix of full, as PowerShell
// accepts for parameter names.
func psAbbreviates(short, full string) bool { return short != "" && strings.HasPrefix(full, short) }

func joinWords(text string, redirs []string) string {
	if len(redirs) == 0 {
		return text
	}
	return text + " " + strings.Join(redirs, " ")
}

// codeRunner rewrites "iex X". A parenthesised X runs the output of its
// pipeline: "X | iex". A literal X is PowerShell code and is read as such.
// Any other X is code that is not known, read as eval of an unknown value.
func (p *psParser) codeRunner(first psArg, args []psArg) (string, bool, error) {
	if len(args) == 2 && args[0].param() && psAbbreviates(strings.ToLower(args[0].raw[1:]), "command") {
		args = args[1:]
	}
	if len(args) != 1 {
		return "", false, nil
	}
	a := args[0]
	switch {
	case a.isParen && len(a.paren) > 0:
		inner := append([]string(nil), a.paren...)
		inner[len(inner)-1] += " | " + first.word
		return strings.Join(inner, "\n"), true, nil
	case a.static:
		sub := &psParser{t: p.t, src: a.raw, depth: p.depth, max: p.max}
		stmts, err := sub.statements(0)
		return strings.Join(stmts, "\n"), true, err
	}
	return "eval " + a.word, true, nil
}

// apply rewrites the arguments of a cmdlet as the arguments of its shell
// command: switches become flags, path parameters become operands, filters
// and switches without effect are left out, and every other word is kept.
func (m psCommandMap) apply(args []psArg) []string {
	var flags, ops []string
	for i := 0; i < len(args); i++ {
		if !args[i].param() {
			ops = append(ops, args[i].word)
			continue
		}
		flag, op, skip := m.applyParam(args, i)
		if flag != "" {
			flags = append(flags, flag)
		}
		if op != "" {
			ops = append(ops, op)
		}
		i += skip
	}
	return append(flags, ops...)
}

// applyParam handles the parameter args[i]. It returns the flag it becomes,
// an operand, and how many following words it took.
func (m psCommandMap) applyParam(args []psArg, i int) (flag, op string, skip int) {
	a := args[i]
	name, val, hasVal := strings.Cut(strings.ToLower(a.raw[1:]), ":")
	key := m.match(name)
	switch {
	case m.switches[key] != "":
		if hasVal && val == "$false" {
			return "", "", 0
		}
		return m.switches[key], "", 0
	case m.operands[key]:
		op, skip = operandValue(args, i, len(name), hasVal)
		return "", op, skip
	case m.drop[key]:
		if hasVal {
			return "", "", 0
		}
		return "", "", 1
	case m.quiet[key]:
		return "", "", 0
	}
	return "", a.word, 0
}

// operandValue returns the value of a path parameter: after its colon, or
// the next word.
func operandValue(args []psArg, i, nameLen int, hasVal bool) (string, int) {
	if hasVal {
		w := newBashWord()
		w.literal(args[i].raw[nameLen+2:])
		return w.String(), 0
	}
	if i+1 < len(args) {
		return args[i+1].word, 1
	}
	return "", 0
}

// match returns the parameter that name abbreviates, or "" when it names
// none or several, as PowerShell refuses an ambiguous prefix.
func (m psCommandMap) match(name string) string {
	keys := make([]string, 0, len(m.switches)+len(m.operands)+len(m.drop)+len(m.quiet))
	for k := range m.switches {
		keys = append(keys, k)
	}
	for _, set := range []nameSet{m.operands, m.drop, m.quiet} {
		for k := range set {
			keys = append(keys, k)
		}
	}
	found, n := "", 0
	for _, k := range keys {
		if k == name {
			return k
		}
		if name != "" && strings.HasPrefix(k, name) {
			found = k
			n++
		}
	}
	if n == 1 {
		return found
	}
	return ""
}
