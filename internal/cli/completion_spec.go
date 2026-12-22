package cli

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// The completion data is read from the usage texts of the message catalog, so
// a new command, subcommand or flag shows up in tab completion as soon as its
// usage text names it. A test fails when a registered command or a long flag of
// its usage text is missing from the candidates.

// descLimit is the longest description a candidate carries.
const descLimit = 100

// valueKind says what a flag or a positional argument takes.
type valueKind string

const (
	kindNone valueKind = ""
	kindEnum valueKind = "enum"
	kindFile valueKind = "file"
	kindDir  valueKind = "dir"
	// The dynamic kinds are filled from the local stores by completion_values.go.
	kindSession valueKind = "session"
	kindRule    valueKind = "rule"
	kindGrant   valueKind = "grant"
)

// flagSpec is one long flag of a usage form.
type flagSpec struct {
	Name string
	// Takes is true when a value follows the flag.
	Takes  bool
	Kind   valueKind
	Values []string
}

// formSpec is one line of a usage text: the words that select it, its flags
// and the first positional argument.
type formSpec struct {
	Path       []string
	Flags      []flagSpec
	Positional string
}

// cmdSpec is everything completion knows about one command.
type cmdSpec struct {
	Name  string
	Desc  string
	Forms []formSpec
	// Descs maps a flag ("--all") or a subcommand word to its first line of help.
	Descs map[string]string
}

var (
	pathWord   = regexp.MustCompile(`^[a-z][a-z0-9-]*(\|[a-z][a-z0-9-]*)*$`)
	enumValue  = regexp.MustCompile(`^[a-z0-9._-]+(\|[a-z0-9._-]+)+$`)
	flagToken  = regexp.MustCompile(`^--[a-z][a-z0-9-]*$`)
	flagHelp   = regexp.MustCompile(`^\s+(--[a-z][a-z0-9-]*)(?:\s+\S+)?\s{2,}(\S.*)$`)
	wordHelp   = regexp.MustCompile(`^\s+([a-z][a-z0-9-]*(?:\|[a-z][a-z0-9-]*)*)\s{2,}(\S.*)$`)
	commandRow = regexp.MustCompile(`^\s{2,}([a-z][a-z0-9-]*)\s{2,}(\S.*)$`)
)

// usageKey is the catalog key of the usage text of a command.
func usageKey(name string) string {
	return "cli.usage." + strings.ReplaceAll(name, "-", "_")
}

// missingKey is how the catalog renders a key it does not have.
const missingKey = "[missing message key]"

// commandSpecs reads the usage texts of the registered commands. flagKinds
// maps "command flag" to the kind of value a flag takes when the usage text
// does not say it (an ID, for example).
func (s shared) commandSpecs(flagKinds map[string]valueKind) []cmdSpec {
	descs := commandDescs(s.Msg.Text("cli.usage.main"))
	out := make([]cmdSpec, 0, len(Names()))
	for _, name := range Names() {
		spec := cmdSpec{Name: name, Desc: descs[name], Descs: map[string]string{}}
		text := s.Msg.Text(usageKey(name))
		if !strings.HasPrefix(text, missingKey) {
			spec.Forms = parseForms(name, text, flagKinds)
			spec.Descs = parseHelp(text)
		}
		out = append(out, spec)
	}
	return out
}

// commandDescs reads the command rows of the main usage text.
func commandDescs(main string) map[string]string {
	out := map[string]string{}
	for _, l := range strings.Split(main, "\n") {
		if m := commandRow.FindStringSubmatch(l); m != nil {
			out[m[1]] = clip(m[2])
		}
	}
	return out
}

// parseHelp reads the help rows of a usage text: a flag or a subcommand word
// followed by two spaces and its description. The description is the first
// sentence of the row and its continuation lines, and the first row of a name
// wins.
func parseHelp(text string) map[string]string {
	out := map[string]string{}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "usage:") || strings.HasPrefix(strings.TrimSpace(l), "zaslon ") {
			continue
		}
		m := flagHelp.FindStringSubmatch(l)
		if m == nil {
			m = wordHelp.FindStringSubmatch(l)
		}
		if m == nil {
			continue
		}
		desc := firstSentence(m[2] + " " + continuation(lines[i+1:], indentOf(l)+1))
		for _, name := range strings.Split(m[1], "|") {
			if _, seen := out[name]; !seen {
				out[name] = clip(desc)
			}
		}
	}
	return out
}

func indentOf(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }

// continuation joins the lines after a help row that are indented deeper than
// the row, up to the first line that is not.
func continuation(rest []string, minIndent int) string {
	var parts []string
	for _, l := range rest {
		if strings.TrimSpace(l) == "" || indentOf(l) < minIndent+8 {
			break
		}
		parts = append(parts, strings.TrimSpace(l))
	}
	return strings.Join(parts, " ")
}

// firstSentence cuts s after its first full stop that ends a sentence.
func firstSentence(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if i := strings.Index(s, ". "); i >= 0 {
		return s[:i]
	}
	return strings.TrimSuffix(s, ".")
}

// clip makes a description one short line.
func clip(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= descLimit {
		return s
	}
	r := []rune(s)[:descLimit]
	return strings.TrimSpace(string(r)) + "..."
}

// usageLines returns the lines of the usage block, a continuation line joined
// to the line before it.
func usageLines(name, text string) []string {
	var lines []string
	in := false
	for _, l := range strings.Split(text, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "usage: zaslon "+name):
			in = true
			lines = append(lines, strings.TrimPrefix(t, "usage: zaslon "+name))
		case in && strings.HasPrefix(t, "zaslon "+name):
			lines = append(lines, strings.TrimPrefix(t, "zaslon "+name))
		case in && t != "":
			lines[len(lines)-1] += " " + t
		default:
			in = false
		}
	}
	return lines
}

// parseForms reads the usage lines of a command into forms. A path word such
// as pre|post|prompt is a choice and becomes one form per alternative.
func parseForms(name, text string, flagKinds map[string]valueKind) []formSpec {
	forms := make([]formSpec, 0, 8)
	for _, line := range usageLines(name, text) {
		toks := strings.Fields(line)
		var path [][]string
		for len(toks) > 0 && pathWord.MatchString(toks[0]) {
			path = append(path, strings.Split(toks[0], "|"))
			toks = toks[1:]
		}
		flags, positional := parseTokens(name, toks, flagKinds)
		for _, p := range expandPaths(path) {
			forms = append(forms, formSpec{Path: p, Flags: flags, Positional: positional})
		}
	}
	return forms
}

// expandPaths turns a list of choices into every path they allow.
func expandPaths(choices [][]string) [][]string {
	paths := [][]string{nil}
	for _, alt := range choices {
		var next [][]string
		for _, p := range paths {
			for _, w := range alt {
				next = append(next, append(append([]string(nil), p...), w))
			}
		}
		paths = next
	}
	return paths
}

// parseTokens reads the flags and the first positional word of a usage line.
func parseTokens(cmd string, toks []string, flagKinds map[string]valueKind) (flags []flagSpec, positional string) {
	for i := 0; i < len(toks); i++ {
		bare := strings.Trim(toks[i], "[]()")
		if !flagToken.MatchString(bare) {
			if positional == "" && isPositional(toks[i]) {
				positional = strings.TrimSuffix(bare, "...")
			}
			continue
		}
		f := flagSpec{Name: strings.TrimPrefix(bare, "--")}
		// A bracket right behind the flag ends it, so it takes no value.
		if !strings.HasSuffix(toks[i], "]") && !strings.HasSuffix(toks[i], ")") && i+1 < len(toks) && isValueToken(toks[i+1]) {
			f.Takes = true
			f.Kind, f.Values = valueOf(cmd, f.Name, strings.Trim(toks[i+1], "[]()"), flagKinds)
			i++
		}
		flags = append(flags, f)
	}
	return flags, positional
}

// isPositional reports a word that names an argument, as FILE.jsonl does.
func isPositional(tok string) bool {
	t := strings.Trim(tok, "[]()")
	return t != "" && !strings.HasPrefix(t, "-") && !strings.HasPrefix(t, `"`) && t != "|" && t != "..."
}

// isValueToken reports a token that can be the value of the flag before it.
func isValueToken(tok string) bool {
	return tok != "|" && !strings.HasPrefix(tok, "-") && !strings.HasPrefix(tok, "[") && !strings.HasPrefix(tok, "(") && !strings.HasPrefix(tok, `"`)
}

// valueOf says what a flag takes: a fixed choice, a path, or the kind the data
// file names for the flag.
func valueOf(cmd, flagName, tok string, flagKinds map[string]valueKind) (valueKind, []string) {
	if enumValue.MatchString(tok) {
		return kindEnum, strings.Split(tok, "|")
	}
	if k := upperKind(tok); k != kindNone {
		return k, nil
	}
	return flagKinds[cmd+" "+flagName], nil
}

// upperKind reads a placeholder such as FILE, PATH or DIR|FILE.
func upperKind(tok string) valueKind {
	kind := kindNone
	for _, part := range strings.Split(tok, "|") {
		switch strings.ToUpper(part) {
		case "FILE", "PATH":
			return kindFile
		case "DIR":
			kind = kindDir
		}
	}
	return kind
}
