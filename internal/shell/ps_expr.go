package shell

import "strings"

// psExpr is what an expression is read as. stmts are the shell statements
// that run while it is evaluated: the pipelines of its parenthesised parts and
// one statement per method call, named after the method, with the arguments as
// words. values are the plain values. A method name is not a command, but
// reading it as one lets the rules see "(New-Object Net.WebClient)
// .DownloadString(url) | iex" as a download piped into iex.
type psExpr struct {
	stmts  []string
	values []string
	redirs []string
	hoist  []string
	// call is set when the last statement produces the value of the
	// expression, so a pipe after it reads its output.
	call bool
}

// text returns the expression as shell text. The last statement is the one a
// following pipe attaches to.
func (e *psExpr) text() string {
	parts := append([]string(nil), e.stmts...)
	if !e.call || len(parts) == 0 {
		last := ":"
		if len(e.values) > 0 {
			last = "echo " + strings.Join(e.values, " ")
		}
		parts = append(parts, last)
	}
	if len(e.redirs) > 0 {
		parts[len(parts)-1] += " " + strings.Join(e.redirs, " ")
	}
	return strings.Join(parts, "\n")
}

// loose reads an expression up to term, which it consumes, or to the end of
// the statement when term is 0. It only looks for the parts that run code:
// parenthesised pipelines, subexpressions, method calls and script blocks.
func (p *psParser) loose(term byte) (psExpr, error) {
	var e psExpr
	if err := p.enter(); err != nil {
		return e, err
	}
	defer p.leave()
	for {
		if err := p.skipBlank(); err != nil {
			return e, err
		}
		done, err := p.looseEnd(term)
		if done || err != nil {
			return e, err
		}
		if err := p.looseItem(&e); err != nil {
			return e, err
		}
	}
}

// looseEnd reports whether the expression ends here and consumes term.
func (p *psParser) looseEnd(term byte) (bool, error) {
	if term == 0 {
		return p.atStatementEnd(), nil
	}
	c := p.peek()
	switch {
	case p.eof():
		return false, errPSSyntax
	case c == term:
		p.pos++
		return true, nil
	case c == ')' || c == '}':
		return false, errPSSyntax
	}
	return false, nil
}

// opens reports an opening bracket, with or without a leading @.
func opens(c, next, bracket byte) bool { return c == bracket || c == '@' && next == bracket }

// redirectAhead reports a redirection operator at pos.
func (p *psParser) redirectAhead() bool {
	c := p.peek()
	return c == '>' || (isDigit(c) || c == '*') && p.peekAt(1) == '>'
}

// looseItem reads one part of an expression.
func (p *psParser) looseItem(e *psExpr) error {
	c, next := p.peek(), p.peekAt(1)
	switch {
	case opens(c, next, '('):
		return p.parenPrimary(e)
	case opens(c, next, '{'):
		return p.block(e)
	case p.redirectAhead():
		r, err := p.redirect()
		e.redirs = append(e.redirs, r)
		return err
	case c == '<':
		return errPSSyntax
	case c == '[':
		if err := p.skipBracket(); err != nil {
			return err
		}
		return p.members(e)
	case strings.IndexByte(",\n\r;|&", c) >= 0:
		p.pos++
		return nil
	}
	return p.looseValue(e)
}

// looseVariable reads a variable and its members. A method call on it is a
// statement of the expression, so "$wc.DownloadString(u) | iex" pipes the
// call into iex.
func (p *psParser) looseVariable(e *psExpr) error {
	p.pos++
	name := p.varName()
	before := len(e.stmts)
	if err := p.members(e); err != nil {
		return err
	}
	if len(e.stmts) > before {
		return nil
	}
	w := newBashWord()
	p.t.psVariable(w, name)
	e.values = append(e.values, w.String())
	e.call = false
	return nil
}

// looseValue reads a variable, a string or a bare token as a value.
func (p *psParser) looseValue(e *psExpr) error {
	c, next := p.peek(), p.peekAt(1)
	if c == '$' && p.startsVariable() && next != '(' && next != '{' {
		return p.looseVariable(e)
	}
	w := newBashWord()
	if err := p.valueWord(w); err != nil {
		return err
	}
	e.values = append(e.values, w.String())
	e.call = false
	return nil
}

// valueWord reads a subexpression, a string or a bare token into w.
func (p *psParser) valueWord(w *bashWord) error {
	switch c := p.peek(); {
	case c == '$' && p.startsVariable():
		return p.dollar(w, false)
	case c == '\'':
		p.pos++
		return p.single(w)
	case c == '"':
		p.pos++
		return p.double(w)
	}
	start := p.pos
	p.pos++
	for !p.eof() && !isWordEnd(p.peek()) && strings.IndexByte("'\"$[", p.peek()) < 0 {
		p.pos++
	}
	w.literal(p.src[start:p.pos])
	return nil
}

// parenPrimary reads (pipeline) or @(statements) and the members after it.
func (p *psParser) parenPrimary(e *psExpr) error {
	if p.peek() == '@' {
		p.pos++
	}
	p.pos++
	inner, err := p.statements(')')
	if err != nil {
		return err
	}
	e.stmts = append(e.stmts, inner...)
	e.call = len(inner) > 0
	return p.members(e)
}

// block reads a script block or a hash table literal. Its statements are
// hoisted behind the statement that holds it.
func (p *psParser) block(e *psExpr) error {
	if p.peek() == '@' {
		p.pos++
	}
	p.pos++
	inner, err := p.statements('}')
	e.hoist = append(e.hoist, inner...)
	return err
}

// skipBracket skips a type literal or an index in brackets.
func (p *psParser) skipBracket() error {
	depth := 0
	for !p.eof() {
		switch p.peek() {
		case '[':
			depth++
		case ']':
			depth--
		}
		p.pos++
		if depth == 0 {
			return nil
		}
	}
	return errPSSyntax
}

// members reads property accesses, indexes and method calls that follow a
// primary expression. Each method call becomes a statement.
func (p *psParser) members(e *psExpr) error {
	for {
		name, ok, err := p.member()
		if err != nil || !ok {
			return err
		}
		if p.peek() != '(' || name == "" {
			continue
		}
		if err := p.methodCall(e, name); err != nil {
			return err
		}
	}
}

// member reads one index, or the name after "." or "::". ok is false when no
// member follows.
func (p *psParser) member() (string, bool, error) {
	switch {
	case p.peek() == '[':
		return "", true, p.skipBracket()
	case p.has("::"):
		p.pos += 2
	case p.peek() == '.' && isVarByte(p.peekAt(1)):
		p.pos++
	default:
		return "", false, nil
	}
	start := p.pos
	for !p.eof() && isVarByte(p.peek()) {
		p.pos++
	}
	return p.src[start:p.pos], true, nil
}

// methodCall reads the arguments of a method call at the opening parenthesis
// and adds the call as a statement.
func (p *psParser) methodCall(e *psExpr, name string) error {
	p.pos++
	args, err := p.loose(')')
	if err != nil {
		return err
	}
	e.stmts = append(e.stmts, args.stmts...)
	e.hoist = append(e.hoist, args.hoist...)
	e.stmts = append(e.stmts, strings.TrimSpace(quoteLit(name)+" "+strings.Join(args.values, " ")))
	e.call = true
	return nil
}
