package uiapp

import (
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/learn"
)

// shapeScript is the placeholder of a program that is a path or a name that a
// shape does not keep, see internal/approval.
const shapeScript = "<script>"

// callShape is what a draft knows of a shell call: the parts of its shape that
// are written out. The shape never carries the value of an operand, so nothing
// here can hold a secret.
type callShape struct {
	Program string
	// Words are the literal words after the program that come before the first
	// flag or placeholder, so they read as sub-commands.
	Words []string
	// Flags are the literal flags, without a value.
	Flags []string
	// Exact is the whole argument vector, set only when the shape is literal.
	Exact []string
}

// parseShape reads a shell shape such as "Bash git push --force <arg>". It
// returns false when the shape names no program that is written out.
func parseShape(shape string) (callShape, bool) {
	rest, ok := strings.CutPrefix(shape, "Bash ")
	if !ok {
		// A shape of another shell tool starts with its tool name.
		_, rest, ok = strings.Cut(shape, " ")
	}
	fields := strings.Fields(rest)
	if !ok || len(fields) == 0 || strings.HasPrefix(fields[0], "<") {
		return callShape{}, false
	}
	cs := callShape{Program: fields[0]}
	leading := true
	for _, f := range fields[1:] {
		switch {
		case strings.HasPrefix(f, "<"):
			leading = false
		case strings.HasPrefix(f, "-"):
			leading = false
			name, _, _ := strings.Cut(f, "=")
			if !slices.Contains(cs.Flags, name) {
				cs.Flags = append(cs.Flags, name)
			}
		case leading:
			cs.Words = append(cs.Words, f)
		}
	}
	cs.Exact, _ = learn.ExactWords("Bash " + rest)
	return cs, true
}

// match is one width of a draft: the parts that the rule names.
type match struct {
	Width   string
	Program string
	Words   []string
	Flags   []string
}

// matches returns the widths a call offers, narrowest first. A width that names
// the same parts as the one before it is left out, so every choice differs.
func (c callShape) matches(order []string) []match {
	all := map[string]match{
		"shape":   {Width: "shape", Program: c.Program, Words: c.Words, Flags: c.Flags},
		"verb":    {Width: "verb", Program: c.Program, Words: c.Words[:min(1, len(c.Words))]},
		"program": {Width: "program", Program: c.Program},
	}
	var out []match
	for _, w := range order {
		m, ok := all[w]
		if !ok {
			continue
		}
		if len(out) > 0 && slices.Equal(out[len(out)-1].Words, m.Words) && slices.Equal(out[len(out)-1].Flags, m.Flags) {
			continue
		}
		out = append(out, m)
	}
	return out
}

// command is the example command line of a match: the parts it names, in an
// order that the shell parser reads back as the same parts.
func (m match) command() string {
	return strings.Join(slices.Concat([]string{m.Program}, m.Words, m.Flags), " ")
}
