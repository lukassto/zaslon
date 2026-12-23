package shell

import (
	"strings"

	"github.com/lukassto/zaslon/internal/longopts"
)

// operandName stands for the argument that a tool appends to the program it
// starts (the test binary of "go test -exec", the file of "rg --pre"). It is
// a variable nothing sets, so the analysis sees an unknown operand.
const operandName = "operand"

// optionValue is one value found in the arguments of a command.
type optionValue struct {
	// opt is the option or variable that carried it.
	opt  string
	text string
	dyn  bool
}

// followOptions follows every option and variable of the command that runs a
// program, as the option_exec table lists them for its name.
func (b *builder) followOptions(fc *followCall) {
	sess := b.cfg.abbrev.Session(fc.name, fieldTexts(fc.args))
	for i := range b.cfg.cmds.optionExec[fc.name] {
		spec := &b.cfg.cmds.optionExec[fc.name][i]
		if spec.kind == valSed {
			b.followSed(fc)
			continue
		}
		vals, unknown := spec.values(fc, sess)
		if unknown {
			b.markDynamic(fc.idx, noteOptionDynamic)
		}
		for _, v := range vals {
			if v.dyn {
				b.markDynamic(fc.idx, noteOptionDynamic)
			}
			b.runOptionValue(fc, spec.kind, v)
		}
	}
}

// runOptionValue analyses what one value would execute, in a child context
// whose label names the command and the option.
func (b *builder) runOptionValue(fc *followCall, kind valueKind, v optionValue) {
	label := optionLabel(kind, fc.name, v.opt)
	c := child(fc.c, label)
	switch kind {
	case valShell:
		b.runString(fc.idx, v.text, c, "")
	case valArgv:
		b.runString(fc.idx, v.text+` "$`+operandName+`"`, c, "")
	case valProgram:
		b.simpleCommand([]field{{text: v.text}, {text: "$" + operandName, dyn: true}}, c, cmdInput{raw: b.raw(v.text)})
	case valExBang:
		if text, ok := exBangText(v.text); ok {
			b.runString(fc.idx, text, c, "")
		}
	case valWritePath:
		b.nullCommand([]Redirect{{Op: ">", Target: v.text, Dynamic: v.dyn}}, assigned{}, c, b.raw(v.text))
	case valSed:
		// A sed script is read by followSed, not run as one value.
	}
}

// Labels of the wrapper chain. The rule remote_code.option-exec asks about
// commands behind optionExecLabel, which is the first word of the label. An
// argv value is judged only through its own commands.
const (
	optionExecLabel = "option_exec"
	optionArgvLabel = "option_argv"
)

// optionLabel names a nested command in the wrapper chain: the kind of value,
// the command and the option or variable.
func optionLabel(kind valueKind, cmd, opt string) string {
	switch kind {
	case valShell, valProgram, valExBang:
		return optionExecLabel + " " + cmd + " " + opt
	case valArgv:
		return optionArgvLabel + " " + cmd + " " + opt
	case valWritePath, valSed:
		// Not run as a program, the label only names the access.
	}
	return cmd + " " + opt
}

// values finds the values of the entry in the call. unknown is set when an
// option could carry a program but its key cannot be read.
func (s *optionSpec) values(fc *followCall, sess *longopts.Session) (out []optionValue, unknown bool) {
	for _, a := range fc.assigns {
		if v, ok := s.envValue(a); ok {
			out = append(out, v)
		}
	}
	for i := 0; i < len(fc.args); i++ {
		opt, val, used := s.optionOrAbbreviation(fc.args, i, sess)
		if opt == "" {
			continue
		}
		i += used
		v, state := s.keyed(val.text, val.dyn)
		unknown = unknown || state == keyUnknown
		if v = strings.TrimSpace(v); state == keyMatch && v != "" && !s.skip[strings.ToLower(v)] {
			out = append(out, optionValue{opt: opt, text: v, dyn: val.dyn})
		}
	}
	return out, unknown
}

// fieldTexts returns the text of each field.
func fieldTexts(fs []field) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.text
	}
	return out
}

// optionOrAbbreviation is optionAt for a word that may also be an abbreviated
// long option of the tool, such as --rs for --rsh. The abbreviation is read
// as the first option of the entry it may stand for.
func (s *optionSpec) optionOrAbbreviation(args []field, i int, sess *longopts.Session) (opt string, val optionValue, used int) {
	opt, val, used = s.optionAt(args, i)
	text := args[i].text
	if opt != "" || sess == nil || !strings.HasPrefix(text, "--") {
		return opt, val, used
	}
	name, rest, hasVal := strings.Cut(text, "=")
	names, _ := sess.Expand(i, name)
	for _, n := range names {
		if n == name || !s.options[n] {
			continue
		}
		alt := append([]field(nil), args...)
		alt[i].text = n
		if hasVal {
			alt[i].text = n + "=" + rest
		}
		if opt, val, used = s.optionAt(alt, i); opt != "" {
			return opt, val, used
		}
	}
	return "", val, 0
}

// optionAt reads the option at index i with its value, which is in the same
// word or in the next one (used is then 1). opt is empty when the word is not
// an option of the entry or its value is missing.
func (s *optionSpec) optionAt(args []field, i int) (opt string, val optionValue, used int) {
	opt, text, next := s.match(args[i].text)
	val = optionValue{opt: opt, text: text, dyn: args[i].dyn}
	if next {
		if i+1 >= len(args) {
			return "", val, 0
		}
		val.text, val.dyn = args[i+1].text, args[i+1].dyn || args[i+1].glob
		used = 1
	}
	return opt, val, used
}

// envValue returns the value of an assignment NAME=value when the entry lists
// NAME.
func (s *optionSpec) envValue(assign string) (optionValue, bool) {
	name, val, ok := strings.Cut(assign, "=")
	if !ok || !s.env[name] {
		return optionValue{}, false
	}
	val = strings.TrimSpace(strings.TrimLeft(val, s.strip))
	return optionValue{opt: name, text: val}, val != ""
}

// match reads one word. It returns the option that matched, the value written
// in the same word, and whether the value is the next word.
func (s *optionSpec) match(t string) (opt, val string, next bool) {
	if len(s.options) == 0 || len(t) < 2 {
		return "", "", false
	}
	if s.options[t] {
		return t, "", true
	}
	if name, v, ok := strings.Cut(t, "="); ok && s.options[name] {
		return name, v, false
	}
	if s.options[plusOption] && t[0] == '+' {
		return plusOption, t[1:], false
	}
	if t[0] != '-' || t[1] == '-' {
		return "", "", false
	}
	return s.shortForm(t)
}

// shortForm finds a one-letter option inside a word that starts with one dash.
// Without cluster the option must come first (-oValue, -Icmd). With cluster it
// may follow other letters (-avze 'ssh -p 22'), and the letters before it are
// taken as flags without a value.
func (s *optionSpec) shortForm(t string) (opt, val string, next bool) {
	last := 2
	if s.cluster {
		last = len(t)
	}
	for j := 1; j < last && j < len(t); j++ {
		name := "-" + t[j:j+1]
		if s.options[name] {
			rest := t[j+1:]
			return name, rest, rest == ""
		}
	}
	return "", "", false
}

// keyState says what keyed found in a value.
type keyState uint8

const (
	keyNone    keyState = iota // another key, or none of ours
	keyMatch                   // a listed key, the value follows it
	keyUnknown                 // the key is built from an expansion
)

// keyed cuts the key off a "Key=value" or "Key value" text when the entry
// lists keys. Without keys the whole text is the value.
func (s *optionSpec) keyed(text string, dyn bool) (string, keyState) {
	if len(s.keys) == 0 {
		return text, keyMatch
	}
	i := strings.IndexAny(text, "= \t")
	key := text
	if i >= 0 {
		key = text[:i]
	}
	switch {
	case s.keys[strings.ToLower(key)] && i >= 0:
		return strings.TrimLeft(text[i:], "= \t"), keyMatch
	case dyn && strings.ContainsAny(key, "$`"):
		return "", keyUnknown
	}
	return "", keyNone
}

// exBangText returns the shell text of an Ex command line that filters or reads
// through the shell: the text after a "!" that follows a range, a colon, a bar,
// a space or the read and silent commands. Other uses of the bang (g!, w!,
// set list!) are not shell.
func exBangText(cmd string) (string, bool) {
	for i := 0; i < len(cmd); i++ {
		if cmd[i] == '!' && bangStartsShell(cmd[:i]) {
			text := strings.TrimSpace(cmd[i+1:])
			return text, text != ""
		}
	}
	return "", false
}

// bangStartsShell reports whether the text before a "!" leaves the bang free
// to start a shell command. After a space the bang is the argument of an Ex
// command ("w !cmd", "silent !cmd"). Glued to a command it is a modifier
// ("w!", "silent!", "g!"), except for "r!" and "read!".
func bangStartsShell(before string) bool {
	trimmed := strings.TrimRight(before, " \t")
	if trimmed == "" || len(trimmed) < len(before) {
		return true
	}
	if strings.IndexByte(":|%.$,0123456789", trimmed[len(trimmed)-1]) >= 0 {
		return true
	}
	return endsWithWord(trimmed, "r") || endsWithWord(trimmed, "read")
}

// endsWithWord reports whether s ends with the whole word w.
func endsWithWord(s, w string) bool {
	if !strings.HasSuffix(s, w) {
		return false
	}
	n := len(s) - len(w)
	return n == 0 || !isLetter(s[n-1])
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
