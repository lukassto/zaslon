package bashread

import (
	"regexp"
	"strings"
)

// Step is one command of a script: its words and whether a pipe led to it.
type Step struct {
	Words     []string
	AfterPipe bool
}

// token splits a script into quoted parts, escapes, runs of separators and
// plain text. A quote that never closes falls through to the single-character
// alternative.
var token = regexp.MustCompile(`(?s)'[^']*'|"(?:\\.|[^"\\])*"|\\.|[|&;\n\r]+|[^'"\\|&;\n\r]+|.`)

const separators = "|&;\n\r"

// SplitSteps splits code on unquoted "| & ; newline". Comments and empty
// parts are dropped.
func SplitSteps(code string) []Step {
	type part struct{ op, text string }
	var parts []part
	var current, operator string
	for _, tok := range token.FindAllString(code, -1) {
		if strings.IndexByte(separators, tok[0]) >= 0 {
			if current != "" {
				parts = append(parts, part{operator, current})
				current, operator = "", ""
			}
			operator += tok
			continue
		}
		current += tok
	}
	if current != "" {
		parts = append(parts, part{operator, current})
	}
	var steps []Step
	for _, p := range parts {
		if words := stepWords(p.text); len(words) > 0 {
			steps = append(steps, Step{Words: words, AfterPipe: strings.Contains(p.op, "|") && !strings.Contains(p.op, "||")})
		}
	}
	return steps
}

func stepWords(text string) []string {
	words, err := Split(text, true)
	if err != nil {
		words = strings.Fields(text)
	}
	for len(words) > 0 && IsAssignment(words[0]) {
		words = words[1:]
	}
	return words
}
