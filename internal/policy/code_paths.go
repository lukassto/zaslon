package policy

import (
	"regexp"
	"strings"
)

// codeCalls finds the calls of interpreter code whose arguments name files or
// command lines. It is built from the call names of access.yaml.
type codeCalls struct {
	re   *regexp.Regexp
	exec map[string]struct{}
}

// newCodeCalls compiles the call names. A name may be dotted (subprocess.run);
// it matches after any non-identifier character, so io.open matches open.
func newCodeCalls(file, exec []string) *codeCalls {
	names := append(append([]string{}, file...), exec...)
	if len(names) == 0 {
		return &codeCalls{}
	}
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = regexp.QuoteMeta(n)
	}
	return &codeCalls{
		re:   regexp.MustCompile(`(?:^|[^\w$])(` + strings.Join(quoted, "|") + `)\b`),
		exec: toSet(exec),
	}
}

// literalAssign finds `name = "literal"` (also Perl's $name and `:=`), so a path
// kept in a variable is followed to the call that opens it.
var literalAssign = regexp.MustCompile(`([A-Za-z_$][\w$]*)\s*:?=\s*[rbuf]{0,2}["'` + "`" + `]`)

// paths returns the string arguments of the file calls and the words of
// the string arguments of the exec calls in code, in order of appearance.
// Strings outside such calls (regular expressions, glob patterns, messages, test
// fixtures) are not returned. An argument that is a variable assigned a string
// literal stands for that literal; a path built at run time is not seen.
func (c *codeCalls) paths(code string) []string {
	if c.re == nil {
		return nil
	}
	vars := assignedLiterals(code)
	var out []string
	seen := map[string]struct{}{}
	add := func(s string) {
		if _, dup := seen[s]; !dup && s != "" {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	for _, m := range c.re.FindAllStringSubmatchIndex(code, -1) {
		_, isExec := c.exec[code[m[2]:m[3]]]
		for _, lit := range argLiterals(code, m[1], vars) {
			if isExec {
				for _, w := range strings.Fields(lit) {
					add(strings.Trim(w, `'"`))
				}
				continue
			}
			add(strings.TrimLeft(lit, "<>+| "))
		}
	}
	return out
}

// assignedLiterals maps each variable that is assigned a string literal to its
// last such literal.
func assignedLiterals(code string) map[string]string {
	vars := map[string]string{}
	for _, m := range literalAssign.FindAllStringSubmatchIndex(code, -1) {
		if lit, _, ok := readLiteral(code, m[1]-1); ok {
			vars[strings.TrimPrefix(code[m[2]:m[3]], "$")] = lit
		}
	}
	return vars
}

// argLiterals returns the string literals in the arguments that start at pos:
// those inside the parentheses that follow, or else the rest of the line.
// Variables that hold a literal count as that literal.
func argLiterals(code string, pos int, vars map[string]string) []string {
	i := skipBlanks(code, pos)
	paren := i < len(code) && code[i] == '('
	if paren {
		i++
	}
	var out []string
	depth := 1
	for i < len(code) {
		c := code[i]
		if c == '"' || c == '\'' || c == '`' {
			lit, next, ok := readLiteral(code, i)
			if !ok {
				return out
			}
			out = append(out, lit)
			i = next
			continue
		}
		if argsEnd(c, paren, &depth) {
			return out
		}
		if !isIdentStart(c) {
			i++
			continue
		}
		name, next := readIdent(code, i)
		if v, ok := vars[strings.TrimPrefix(name, "$")]; ok && (next >= len(code) || code[next] != '(') {
			out = append(out, v)
		}
		i = next
	}
	return out
}

func skipBlanks(code string, i int) int {
	for i < len(code) && (code[i] == ' ' || code[i] == '\t') {
		i++
	}
	return i
}

// argsEnd tracks the parenthesis depth of c and reports whether the arguments
// end there: the closing parenthesis, or without one, the end of the statement.
func argsEnd(c byte, paren bool, depth *int) bool {
	switch {
	case paren && c == '(':
		*depth++
	case paren && c == ')':
		*depth--
		return *depth == 0
	case !paren && (c == '\n' || c == ';'):
		return true
	}
	return false
}

// readIdent returns the identifier that starts at i and the index after it.
func readIdent(code string, i int) (string, int) {
	j := i
	for j < len(code) && (isIdentStart(code[j]) || code[j] >= '0' && code[j] <= '9') {
		j++
	}
	return code[i:j], j
}

func isIdentStart(c byte) bool {
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// readLiteral reads the string literal whose opening quote is at i and returns
// its text without the quotes and the index after the closing quote. A backslash
// escapes the next character, which is kept as written.
func readLiteral(code string, i int) (string, int, bool) {
	q := code[i]
	for j := i + 1; j < len(code); j++ {
		switch code[j] {
		case '\\':
			j++
		case q:
			return code[i+1 : j], j + 1, true
		}
	}
	return "", len(code), false
}
