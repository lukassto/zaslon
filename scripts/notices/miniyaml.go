package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// The generator reads two small configuration files and may use the standard
// library only, so this file parses the strict YAML subset those files use:
// block maps, block lists, plain, single quoted and double quoted scalars, the
// empty flow list "[]" and full line or trailing comments. Everything else is
// an error, never a silent misreading.

type kind int

const (
	kindScalar kind = iota
	kindList
	kindMap
)

// node is one parsed value. Maps keep their key order for stable errors.
type node struct {
	kind   kind
	scalar string
	items  []*node
	keys   []string
	fields map[string]*node
}

type yamlLine struct {
	indent int
	text   string
	num    int
}

type yamlParser struct {
	lines []yamlLine
	pos   int
}

var errYAML = errors.New("yaml")

func yamlErr(num int, format string, args ...any) error {
	return fmt.Errorf("%w: line %d: %s", errYAML, num, fmt.Sprintf(format, args...))
}

// parseYAML parses src into a tree. An empty document is an empty map.
func parseYAML(src string) (*node, error) {
	lines, err := splitYAML(src)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return &node{kind: kindMap, fields: map[string]*node{}}, nil
	}
	p := &yamlParser{lines: lines}
	n, err := p.block(lines[0].indent)
	if err != nil {
		return nil, err
	}
	if p.pos < len(p.lines) {
		return nil, yamlErr(p.lines[p.pos].num, "unexpected indentation")
	}
	return n, nil
}

func splitYAML(src string) ([]yamlLine, error) {
	var out []yamlLine
	for i, raw := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		if strings.ContainsRune(raw, '\t') {
			return nil, yamlErr(i+1, "tabs are not allowed")
		}
		text := strings.TrimRight(stripComment(raw), " ")
		trimmed := strings.TrimLeft(text, " ")
		if trimmed == "" {
			continue
		}
		out = append(out, yamlLine{indent: len(text) - len(trimmed), text: trimmed, num: i + 1})
	}
	return out, nil
}

// stripComment removes a comment that starts at a "#" at the beginning of the
// line or after a space, outside of quotes.
func stripComment(s string) string {
	var quote rune
	prev := ' '
	for i, r := range s {
		switch {
		case quote != 0:
			if closesQuote(quote, r, prev) {
				quote = 0
			}
		case opensQuote(r, prev):
			quote = r
		case r == '#' && prev == ' ':
			return s[:i]
		}
		prev = r
	}
	return s
}

func opensQuote(r, prev rune) bool {
	return (r == '"' || r == '\'') && (prev == ' ' || prev == '[')
}

func closesQuote(quote, r, prev rune) bool {
	return r == quote && (quote == '\'' || prev != '\\')
}

func isItem(text string) bool { return text == "-" || strings.HasPrefix(text, "- ") }

func (p *yamlParser) block(indent int) (*node, error) {
	if isItem(p.lines[p.pos].text) {
		return p.list(indent)
	}
	return p.mapping(indent)
}

func (p *yamlParser) list(indent int) (*node, error) {
	n := &node{kind: kindList}
	for p.pos < len(p.lines) {
		l := p.lines[p.pos]
		if l.indent < indent || !isItem(l.text) {
			break
		}
		if l.indent > indent {
			return nil, yamlErr(l.num, "unexpected indentation")
		}
		item, err := p.item(l)
		if err != nil {
			return nil, err
		}
		n.items = append(n.items, item)
	}
	return n, nil
}

// item parses one list entry. "- key: value" is rewritten into a map line that
// sits where the key starts, so the following keys line up with it.
func (p *yamlParser) item(l yamlLine) (*node, error) {
	rest := strings.TrimLeft(strings.TrimPrefix(l.text, "-"), " ")
	if rest == "" {
		p.pos++
		return p.nested(l.indent)
	}
	if rest[0] != '"' && rest[0] != '\'' && !isItem(rest) {
		if _, _, ok := splitKV(rest); ok {
			offset := len(l.text) - len(rest)
			p.lines[p.pos] = yamlLine{indent: l.indent + offset, text: rest, num: l.num}
			return p.mapping(l.indent + offset)
		}
	}
	p.pos++
	return scalarNode(rest, l.num)
}

// nested parses the block below a line that carries no value of its own.
func (p *yamlParser) nested(indent int) (*node, error) {
	if p.pos < len(p.lines) && p.lines[p.pos].indent > indent {
		return p.block(p.lines[p.pos].indent)
	}
	return &node{kind: kindScalar}, nil
}

func (p *yamlParser) mapping(indent int) (*node, error) {
	n := &node{kind: kindMap, fields: map[string]*node{}}
	for p.pos < len(p.lines) {
		l := p.lines[p.pos]
		if l.indent < indent || isItem(l.text) {
			break
		}
		if l.indent > indent {
			return nil, yamlErr(l.num, "unexpected indentation")
		}
		key, val, ok := splitKV(l.text)
		if !ok {
			return nil, yamlErr(l.num, "expected \"key: value\"")
		}
		if _, dup := n.fields[key]; dup {
			return nil, yamlErr(l.num, "duplicate key %q", key)
		}
		child, err := p.value(l, val)
		if err != nil {
			return nil, err
		}
		n.keys = append(n.keys, key)
		n.fields[key] = child
	}
	return n, nil
}

func (p *yamlParser) value(l yamlLine, val string) (*node, error) {
	p.pos++
	if val != "" {
		return scalarNode(val, l.num)
	}
	if p.pos < len(p.lines) && p.lines[p.pos].indent == l.indent && isItem(p.lines[p.pos].text) {
		return p.list(l.indent)
	}
	return p.nested(l.indent)
}

// splitKV splits "key: value". The key is plain text.
func splitKV(text string) (key, val string, ok bool) {
	for i := range len(text) {
		if text[i] == ':' && (i == len(text)-1 || text[i+1] == ' ') {
			key = strings.TrimSpace(text[:i])
			if key == "" || strings.ContainsAny(key, `"'`) {
				return "", "", false
			}
			return key, strings.TrimSpace(text[i+1:]), true
		}
	}
	return "", "", false
}

// unsupportedStarts are the first characters of YAML features that the
// subset does not have: flow collections, block scalars, anchors and aliases.
const unsupportedStarts = "[{|>&*"

func scalarNode(s string, num int) (*node, error) {
	switch {
	case s == "[]":
		return &node{kind: kindList}, nil
	case s[0] == '"':
		v, err := strconv.Unquote(s)
		if err != nil {
			return nil, yamlErr(num, "bad double quoted string")
		}
		return &node{kind: kindScalar, scalar: v}, nil
	case s[0] == '\'':
		if len(s) < 2 || s[len(s)-1] != '\'' {
			return nil, yamlErr(num, "bad single quoted string")
		}
		return &node{kind: kindScalar, scalar: strings.ReplaceAll(s[1:len(s)-1], "''", "'")}, nil
	case strings.IndexByte(unsupportedStarts, s[0]) >= 0:
		return nil, yamlErr(num, "unsupported syntax %q", s)
	}
	return &node{kind: kindScalar, scalar: s}, nil
}
