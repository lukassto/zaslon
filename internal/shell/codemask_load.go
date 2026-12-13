package shell

import (
	"fmt"
	"regexp"
)

// maskEntry is the data form of the lexical rules of a language, the mask key
// of an interpreter in interpreters.yml.
type maskEntry struct {
	// LineComments are the markers of comments that end at the line end.
	LineComments []string `yaml:"line_comments"`
	// BlockComments are pairs of an opening and a closing marker.
	BlockComments [][]string `yaml:"block_comments"`
	// Multiline says that a string in single quotes may span lines.
	Multiline bool `yaml:"multiline"`
	// Triple says that a quote written three times opens a long string.
	Triple bool `yaml:"triple"`
	// Backtick says that backticks hold a command or template that is kept
	// as written.
	Backtick bool `yaml:"backtick"`
	// RegexSlash is "any" when a slash outside strings may open a regular
	// expression, "context" when only where an expression may start, "" when
	// the language has no regular expression literals.
	RegexSlash string `yaml:"regex_slash"`
	// Interpolation lists the strings that may hold code and stay unmasked.
	Interpolation []interpolationEntry `yaml:"interpolation"`
	// Bail is a regular expression for constructs the tokenizer does not
	// understand. Code that matches it anywhere is not masked.
	Bail string `yaml:"bail"`
}

type interpolationEntry struct {
	Quotes  string   `yaml:"quotes"`
	Prefix  string   `yaml:"prefix"`
	Markers []string `yaml:"markers"`
}

// compileMask validates and compiles a mask entry. A nil entry gives a
// language whose code is not masked.
func compileMask(what string, e *maskEntry) (maskLang, error) {
	if e == nil {
		return maskLang{}, nil
	}
	l := maskLang{
		on: true, lineComments: e.LineComments, multiline: e.Multiline, triple: e.Triple, backtick: e.Backtick,
		regexSlash: e.RegexSlash,
	}
	switch e.RegexSlash {
	case "", "any", "context":
	default:
		return l, fmt.Errorf("%s: mask regex_slash %q is not any or context", what, e.RegexSlash)
	}
	var err error
	if l.blockComments, err = compileBlocks(what, e.BlockComments); err != nil {
		return l, err
	}
	if l.interpolation, err = compileInterpolation(what, e.Interpolation); err != nil {
		return l, err
	}
	if e.Bail != "" {
		if l.bail, err = regexp.Compile(e.Bail); err != nil {
			return l, fmt.Errorf("%s: mask bail: %w", what, err)
		}
	}
	return l, nil
}

func compileBlocks(what string, in [][]string) ([][2]string, error) {
	var out [][2]string
	for _, p := range in {
		if len(p) != 2 || p[0] == "" || p[1] == "" {
			return nil, fmt.Errorf("%s: mask block_comments needs pairs of two markers", what)
		}
		out = append(out, [2]string{p[0], p[1]})
	}
	return out, nil
}

func compileInterpolation(what string, in []interpolationEntry) ([]interpolation, error) {
	var out []interpolation
	for _, e := range in {
		if e.Quotes == "" || len(e.Markers) == 0 {
			return nil, fmt.Errorf("%s: mask interpolation needs quotes and markers", what)
		}
		out = append(out, interpolation{quotes: e.Quotes, prefix: e.Prefix, markers: e.Markers})
	}
	return out, nil
}
