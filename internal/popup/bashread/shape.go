package bashread

import (
	"strings"

	"github.com/lukassto/zaslon/internal/popup/conf"
)

// Refusal says why no time permission is offered for a request.
type Refusal string

// The refusals. Each one maps to a refusal_* message.
const (
	RefuseNone     Refusal = ""
	RefuseNoProj   Refusal = "no_project"
	RefuseTool     Refusal = "tool"
	RefuseCompound Refusal = "compound"
	RefuseEnv      Refusal = "env"
	RefuseParse    Refusal = "parse"
	RefuseProgram  Refusal = "program"
	RefuseArgs     Refusal = "args"
	RefusePath     Refusal = "path"
	RefuseEmpty    Refusal = "empty"
)

// ShapeResult is a shape, or the reason why none is defined (only "Allow once").
type ShapeResult struct {
	Shape   string
	Refusal Refusal
}

// Defined says whether a time permission can name a shape for the request.
func (r ShapeResult) Defined() bool { return r.Refusal == RefuseNone }

func refused(r Refusal) ShapeResult { return ShapeResult{Refusal: r} }

const (
	unquotedForbidden = "|&;<>()`$\\#\n\r"
	doubleForbidden   = "$`\\\n\r"
)

// unsafeSyntax scans quote by quote and returns a refusal for operators,
// expansions or doubt.
func unsafeSyntax(code string) Refusal {
	var quote byte
	for i := 0; i < len(code); i++ {
		c := code[i]
		next, refusal := scanQuote(quote, c)
		if refusal != RefuseNone {
			return refusal
		}
		quote = next
	}
	if quote != 0 {
		return RefuseParse
	}
	return RefuseNone
}

// scanQuote takes one byte in the given quote state and returns the new state
// or a refusal.
func scanQuote(quote, c byte) (byte, Refusal) {
	switch {
	case quote == '\'':
		if c == '\'' {
			return 0, RefuseNone
		}
	case quote == '"':
		if c == '"' {
			return 0, RefuseNone
		}
		if strings.IndexByte(doubleForbidden, c) >= 0 {
			return quote, RefuseCompound
		}
	case c == '\'' || c == '"':
		return c, RefuseNone
	case strings.IndexByte(unquotedForbidden, c) >= 0:
		return quote, RefuseCompound
	}
	return quote, RefuseNone
}

// ShapeRules is the [shape] configuration as sets.
type ShapeRules struct {
	conf.Shape
	subTools, blocked, unwindowable, dangerous map[string]bool
}

// NewShapeRules prepares the lookups of a [shape] table.
func NewShapeRules(s conf.Shape) ShapeRules {
	return ShapeRules{Shape: s, subTools: set(s.SubcommandTools), blocked: set(s.BlockedSubcommands), unwindowable: set(s.UnwindowablePrograms), dangerous: set(s.DangerousArgs)}
}

func (r ShapeRules) checkWords(words []string) Refusal {
	prog := words[0]
	if IsAssignment(prog) {
		return RefuseEnv
	}
	if strings.Contains(prog, "/") || r.unwindowable[prog] {
		return RefuseProgram
	}
	for _, w := range words[1:] {
		if r.dangerous[w] {
			return RefuseArgs
		}
		for _, p := range r.DangerousArgPrefixes {
			if strings.HasPrefix(w, p) {
				return RefuseArgs
			}
		}
	}
	return RefuseNone
}

func (r ShapeRules) subcommandShape(words []string) ShapeResult {
	prog := words[0]
	if !r.subTools[prog] || len(words) < 2 {
		return ShapeResult{Shape: prog}
	}
	sub := words[1]
	switch {
	case strings.HasPrefix(sub, "-"):
		return refused(RefuseParse)
	case r.blocked[sub]:
		return refused(RefuseProgram)
	}
	return ShapeResult{Shape: prog + " " + sub}
}

// BashShape is the shape of a simple command: the program, plus the first
// subcommand word for known tools.
func (r ShapeRules) BashShape(command string) ShapeResult {
	code := strings.TrimSpace(StripTrailingReason(command))
	if bad := unsafeSyntax(code); bad != RefuseNone {
		return refused(bad)
	}
	words, err := Split(code, false)
	if err != nil {
		return refused(RefuseParse)
	}
	if len(words) == 0 {
		return refused(RefuseEmpty)
	}
	if bad := r.checkWords(words); bad != RefuseNone {
		return refused(bad)
	}
	return r.subcommandShape(words)
}
