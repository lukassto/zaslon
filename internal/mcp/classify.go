package mcp

import (
	"strings"
	"unicode"
)

// Class says what a tool does, judged from its name only.
type Class string

// Tool classes.
const (
	ClassRead    Class = "read"
	ClassWrite   Class = "write"
	ClassDanger  Class = "danger"
	ClassUnknown Class = "unknown"
)

// Classify classifies a tool name (the part after the server). A name is a
// hint a server chooses itself, so the class is a default and not a promise.
func (c *Catalog) Classify(tool string) Class {
	ws := words(tool)
	if len(ws) == 0 {
		return ClassUnknown
	}
	if cl, ok := c.words[ws[0]]; ok {
		return cl
	}
	found := ClassUnknown
	for _, w := range ws[1:] {
		switch c.words[w] {
		case ClassDanger:
			return ClassDanger
		case ClassWrite:
			found = ClassWrite
		case ClassRead:
			if found == ClassUnknown {
				found = ClassRead
			}
		case ClassUnknown:
		}
	}
	return found
}

// words splits a tool name at separators and at lower to upper case changes.
func words(name string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	var prev rune
	for _, r := range name {
		if strings.ContainsRune(wordSeparators, r) || (unicode.IsUpper(r) && unicode.IsLower(prev)) {
			flush()
		}
		if !strings.ContainsRune(wordSeparators, r) {
			cur = append(cur, r)
		}
		prev = r
	}
	flush()
	return out
}

// wordSeparators split a tool name into words.
const wordSeparators = "_-. :/"

// splitTool splits mcp__server__tool. ok is false for any other shape.
func splitTool(name string) (server, tool string, ok bool) {
	rest, found := strings.CutPrefix(name, "mcp__")
	if !found || rest == "" {
		return "", "", false
	}
	server, tool, _ = strings.Cut(rest, "__")
	return server, tool, server != ""
}

// Split returns the server and tool of an MCP tool name.
func Split(name string) (server, tool string, ok bool) { return splitTool(name) }

// glob matches name against a pattern in which "*" is any run of characters
// (also none) and "?" is one character. Nothing else is special. The work is
// the product of both lengths, whatever the pattern looks like.
func glob(pattern, name string) bool {
	n := []rune(name)
	// ok[j] says that the pattern read so far matches the first j runes of name.
	ok := make([]bool, len(n)+1)
	ok[0] = true
	for _, pr := range pattern {
		if pr == '*' {
			for j := 1; j <= len(n); j++ {
				ok[j] = ok[j] || ok[j-1]
			}
			continue
		}
		next := make([]bool, len(n)+1)
		for j := 1; j <= len(n); j++ {
			next[j] = ok[j-1] && (pr == '?' || pr == n[j-1])
		}
		ok = next
	}
	return ok[len(n)]
}
