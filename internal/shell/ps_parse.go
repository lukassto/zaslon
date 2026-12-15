package shell

import (
	"strings"
	"unicode/utf8"
)

// translatePS reads a PowerShell command string and returns the shell line it
// is read as. maxDepth bounds the nesting of statements and expressions.
func translatePS(t *winTables, src string, maxDepth int) (string, error) {
	if !utf8.ValidString(src) {
		return "", errWinNotText
	}
	p := &psParser{t: t, src: src, max: maxDepth}
	stmts, err := p.statements(0)
	if err != nil {
		return "", err
	}
	return strings.Join(stmts, "\n"), nil
}

// statements reads statements up to term, which it consumes, or to the end of
// the string when term is 0. Script blocks met on the way follow the statement
// that holds them, so their code is analysed even though it may run later or
// not at all.
func (p *psParser) statements(term byte) ([]string, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()
	var out []string
	for {
		done, err := p.statementsEnd(term)
		if done || err != nil {
			return out, err
		}
		text, hoist, err := p.chain()
		if err != nil {
			return nil, err
		}
		out = append(out, text)
		out = append(out, hoist...)
	}
}

// statementsEnd skips separators and reports whether the statement list
// ends here, consuming term.
func (p *psParser) statementsEnd(term byte) (bool, error) {
	if err := p.skipSeparators(); err != nil {
		return false, err
	}
	c := p.peek()
	switch {
	case p.eof():
		if term != 0 {
			return false, errPSSyntax
		}
		return true, nil
	case term != 0 && c == term:
		p.pos++
		return true, nil
	case c == ')' || c == '}' || c == '|' || c == 0:
		return false, errPSSyntax
	}
	return false, nil
}

// chain reads pipelines joined by && and ||, and a trailing & that runs the
// chain as a background job.
func (p *psParser) chain() (string, []string, error) {
	var sb strings.Builder
	var hoist []string
	for {
		text, h, err := p.pipeline()
		if err != nil {
			return "", nil, err
		}
		sb.WriteString(text)
		hoist = append(hoist, h...)
		if err := p.skipBlank(); err != nil {
			return "", nil, err
		}
		if !p.has("&&") && !p.has("||") {
			break
		}
		sb.WriteString(" " + p.src[p.pos:p.pos+2] + " ")
		p.pos += 2
		if err := p.skipSeparators(); err != nil {
			return "", nil, err
		}
	}
	if p.peek() == '&' {
		p.pos++
		sb.WriteString(" &")
	}
	return sb.String(), hoist, nil
}

// pipeline reads statements joined by |.
func (p *psParser) pipeline() (string, []string, error) {
	var parts, hoist []string
	for {
		text, h, err := p.statement()
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, text)
		hoist = append(hoist, h...)
		if err := p.skipBlank(); err != nil {
			return "", nil, err
		}
		if p.peek() != '|' || p.peekAt(1) == '|' {
			return strings.Join(parts, " | "), hoist, nil
		}
		p.pos++
		if err := p.skipSeparators(); err != nil {
			return "", nil, err
		}
	}
}

// statement reads one element of a pipeline.
func (p *psParser) statement() (string, []string, error) {
	if err := p.skipBlank(); err != nil {
		return "", nil, err
	}
	switch {
	case p.callOperatorAhead():
		p.pos++
		if err := p.skipBlank(); err != nil {
			return "", nil, err
		}
		return p.command()
	case p.atStatementEnd() || p.peek() == '&':
		return "", nil, errPSSyntax
	case p.peek() == '$' && p.assignmentAhead():
		return p.assignment()
	case p.keywordAhead():
		e, err := p.loose(0)
		e.call, e.values = false, nil
		return e.text(), e.hoist, err
	case p.expressionAhead():
		e, err := p.loose(0)
		return e.text(), e.hoist, err
	}
	return p.command()
}

// callOperatorAhead reports the call operator & or the dot-source operator
// in front of a command. ".\x.ps1" is a path, not the operator.
func (p *psParser) callOperatorAhead() bool {
	c := p.peek()
	return (c == '&' || c == '.') && strings.IndexByte(" \t'\"$({", p.peekAt(1)) >= 0
}

// expressionAhead reports a statement that starts with a value, which
// PowerShell reads as an expression and not as a command.
func (p *psParser) expressionAhead() bool {
	c := p.peek()
	if strings.IndexByte("$(@['\"", c) >= 0 || isDigit(c) {
		return true
	}
	return c == '-' && isDigit(p.peekAt(1))
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// keywordAhead reports whether the statement starts with a language keyword.
func (p *psParser) keywordAhead() bool {
	end := p.pos
	for end < len(p.src) && (isIdentByte(p.src[end]) && p.src[end] != '-') {
		end++
	}
	if end == p.pos || !p.t.psKeywords[strings.ToLower(p.src[p.pos:end])] {
		return false
	}
	return end == len(p.src) || isWordEnd(p.src[end])
}

// assignmentAhead reports whether the statement assigns a variable.
func (p *psParser) assignmentAhead() bool {
	i := p.skipVarName(p.pos + 1)
	for i < len(p.src) && (p.src[i] == ' ' || p.src[i] == '\t') {
		i++
	}
	if i < len(p.src) && strings.IndexByte("+-*/%", p.src[i]) >= 0 {
		i++
	}
	if i >= len(p.src) || p.src[i] != '=' {
		return false
	}
	return i+1 == len(p.src) || p.src[i+1] != '='
}

// skipVarName returns the index after a variable name that starts at i.
func (p *psParser) skipVarName(i int) int {
	for i < len(p.src) && (isVarByte(p.src[i]) || p.src[i] == ':') {
		i++
	}
	return i
}

// isVarByte reports a byte of a variable name.
func isVarByte(c byte) bool { return isIdentByte(c) && c != '-' }

// assignment reads "$name = value". A literal value is kept, so a later use
// of the variable resolves to it; any other value is the output of the
// statement that computes it.
func (p *psParser) assignment() (string, []string, error) {
	start := p.pos + 1
	p.pos = p.skipVarName(start)
	name := p.src[start:p.pos]
	for p.peek() != '=' {
		p.pos++
	}
	p.pos++
	target := psAssignTarget(p.t, name)
	if err := p.skipBlank(); err != nil {
		return "", nil, err
	}
	if lit, ok, err := p.literalValue(); ok || err != nil {
		return target + "=" + lit, nil, err
	}
	text, hoist, err := p.pipeline()
	return target + `="$(` + text + "\n" + `)"`, hoist, err
}

// psAssignTarget returns the shell variable an assignment sets.
func psAssignTarget(t *winTables, name string) string {
	if env, ok := psEnvName(name); ok && validName(env) {
		return env
	}
	ref, constant := t.psVarRef(name)
	if constant || ref == "" {
		return "PS_constant"
	}
	return ref
}

// literalValue reads a value that is one literal word and ends the statement.
// It leaves the position unchanged when the value is anything else.
func (p *psParser) literalValue() (string, bool, error) {
	start := p.pos
	if c := p.peek(); c != '\'' && c != '"' {
		return "", false, nil
	}
	a, err := p.arg()
	if err != nil {
		return "", false, err
	}
	if err := p.skipBlank(); err != nil {
		return "", false, err
	}
	if a.static && p.atStatementEnd() && p.peek() != '|' {
		return a.word, true, nil
	}
	p.pos = start
	return "", false, nil
}
