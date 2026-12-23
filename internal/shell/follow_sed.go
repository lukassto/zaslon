package shell

import "strings"

// sedArgs is what the options of a sed call say about its script.
type sedArgs struct {
	// scripts are the texts of -e and --expression, in order.
	scripts []field
	// hasFile is set when -f or --file names a script file, which is not read.
	hasFile bool
	// operands are the words that are not options.
	operands []field
	// dynamic is set when an option word could not be resolved.
	dynamic bool
	// bareI is set after -i without an attached suffix. BSD sed takes the suffix
	// as the next word, empty or like ".bak", GNU sed takes none. A word that is
	// empty or starts with a dot cannot begin a sed script, so it is the suffix.
	bareI bool
}

// followSed reads the script of a sed call and follows what it executes and
// writes. Several -e scripts are joined by newlines, as sed does. Without -e
// and -f the first operand is the script. A script file is not read.
func (b *builder) followSed(fc *followCall) {
	a := parseSedArgs(fc.args)
	script := a.operands
	if len(a.scripts) > 0 || a.hasFile {
		script = a.scripts
	} else if len(script) > 0 {
		script = script[:1]
	}
	if a.dynamic {
		b.markDynamic(fc.idx, noteSedScript)
	}
	if len(script) == 0 {
		return
	}
	texts := make([]string, len(script))
	dyn := false
	for i, f := range script {
		texts[i] = f.text
		if f.dyn {
			texts[i] = unquoteWritten(f.text)
		}
		dyn = dyn || f.dyn
	}
	b.followSedFindings(fc, scanSed(strings.Join(texts, "\n"), dyn))
}

// followSedFindings turns what a script does into commands and file accesses.
func (b *builder) followSedFindings(fc *followCall, res sedFindings) {
	if res.unreadable || res.runsPattern {
		b.markDynamic(fc.idx, noteSedScript)
	}
	for _, text := range res.execs {
		b.runOptionValue(fc, valShell, optionValue{opt: "e", text: text})
	}
	b.sedFiles(fc, res.writes, ">", "w")
	b.sedFiles(fc, res.reads, "<", "r")
}

// sedFiles records the files of one kind of access as redirects of a null
// command, which the path rules judge like a shell redirect.
func (b *builder) sedFiles(fc *followCall, files []sedFile, op, opt string) {
	for _, f := range files {
		if f.dyn {
			b.markDynamic(fc.idx, noteSedScript)
		}
		c := child(fc.c, fc.name+" "+opt)
		b.nullCommand([]Redirect{{Op: op, Target: f.path, Dynamic: f.dyn}}, assigned{}, c, b.raw(f.path))
	}
}

// parseSedArgs splits the arguments of sed into scripts, script files and
// operands. Options may stand between operands, "--" ends them.
func parseSedArgs(args []field) sedArgs {
	var a sedArgs
	for i := 0; i < len(args); i++ {
		if args[i].text == "--" {
			a.operands = append(a.operands, args[i+1:]...)
			break
		}
		i = a.word(args, i)
	}
	return a
}

// word reads the option or operand at index i and returns the index of the
// last word it used.
func (a *sedArgs) word(args []field, i int) int {
	f := args[i]
	switch {
	case len(f.text) < 2 || f.text[0] != '-':
		skip := a.bareI && (f.text == "" || f.text[0] == '.')
		a.bareI = false
		if !skip {
			a.operands = append(a.operands, f)
		}
	case f.dyn:
		a.dynamic = true
	case f.text[1] == '-':
		return a.long(args, i)
	default:
		return a.short(args, i)
	}
	return i
}

// abbreviates reports whether name is a long option name given in full or
// shortened to at least min characters, as getopt accepts.
func abbreviates(name, full string, minLen int) bool {
	return len(name) >= minLen && strings.HasPrefix(full, name)
}

// long reads one long option and returns the index of its last word.
func (a *sedArgs) long(args []field, i int) int {
	name, val, inline := strings.Cut(args[i].text, "=")
	switch {
	case abbreviates(name, "--expression", 3):
		return a.takeScript(args, i, val, inline)
	case abbreviates(name, "--file", 4):
		a.hasFile = true
		return skipValue(args, i, inline)
	case abbreviates(name, "--line-length", 3):
		return skipValue(args, i, inline)
	}
	return i
}

// short reads a cluster of one-letter options and returns the index of its
// last word. e, f and l take a value, the rest of the word or the next word, and
// i takes the rest of the word as a suffix.
func (a *sedArgs) short(args []field, i int) int {
	t := args[i].text
	for j := 1; j < len(t); j++ {
		rest := t[j+1:]
		switch t[j] {
		case 'e':
			return a.takeScript(args, i, rest, rest != "")
		case 'f':
			a.hasFile = true
			return skipValue(args, i, rest != "")
		case 'l':
			return skipValue(args, i, rest != "")
		case 'i':
			a.bareI = rest == ""
			return i
		}
	}
	return i
}

// takeScript records the script given with an option, either in the same word
// or in the next, and returns the index of the last word used.
func (a *sedArgs) takeScript(args []field, i int, inline string, has bool) int {
	if has {
		a.scripts = append(a.scripts, field{text: inline, dyn: args[i].dyn})
		return i
	}
	if i+1 < len(args) {
		a.scripts = append(a.scripts, args[i+1])
		return i + 1
	}
	return i
}

// skipValue returns the index of the last word of an option whose value is
// either inline or the next word.
func skipValue(args []field, i int, inline bool) int {
	if inline || i+1 >= len(args) {
		return i
	}
	return i + 1
}

// unquoteWritten removes the double quotes around a word that is kept as
// written, which is how the analysis hands over a word with an expansion. A
// script with other quoting stays as it is and is read as far as it parses.
func unquoteWritten(t string) string {
	if len(t) >= 2 && t[0] == '"' && t[len(t)-1] == '"' && !strings.Contains(t[1:len(t)-1], `"`) {
		return t[1 : len(t)-1]
	}
	return t
}
