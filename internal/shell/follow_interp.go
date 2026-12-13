package shell

import "strings"

// interpScan collects the code of an interpreter command line.
type interpScan struct {
	spec    *interpreterSpec
	codes   []string
	dynamic bool
	// inline is set when some code came from a word of the command line.
	inline bool
	// viaFile is set when the program is in a file, which is not visible.
	viaFile bool
}

// followInterpreter records the code string of a foreign-language one-liner.
// The code is not parsed: it is another language, the caller inspects it as
// text.
//
// An interpreter started with no program and no file reads its program from
// standard input, so the body of a heredoc or here-string counts as the code:
// otherwise the same one-liner would be judged when given to -c and ignored
// when given on standard input.
func (b *builder) followInterpreter(idx int, lang string, args []field, in cmdInput) {
	spec := b.cfg.interps.specs[lang]
	sc := interpScan{spec: &spec}
	sc.scan(args)
	if len(sc.codes) == 0 && !sc.viaFile && stdinProgram(args) {
		sc.addStdinBodies(in.redirs)
	}
	if sc.viaFile || len(sc.codes) == 0 {
		return
	}
	cmd := &b.a.Commands[idx]
	cmd.Interpreter = lang
	cmd.Code = strings.Join(sc.codes, "\n")
	cmd.CodeBlock = !sc.inline
	if !sc.dynamic {
		cmd.CodeMasked, _ = spec.mask.mask(cmd.Code)
	}
	if sc.dynamic {
		b.markDynamic(idx, noteInterpreter)
	}
}

// addStdinBodies takes the bodies of heredocs and here-strings as code.
func (s *interpScan) addStdinBodies(redirs []Redirect) {
	for _, r := range redirs {
		if isHereText(r.Op) && r.Body != "" {
			s.codes = append(s.codes, r.Body)
			s.inline = s.inline || r.Op == "<<<"
		}
		s.dynamic = s.dynamic || r.BodyDynamic
	}
}

// isHereText reports whether op is a heredoc or here-string operator.
func isHereText(op string) bool { return op == "<<" || op == "<<-" || op == "<<<" }

// stdinProgram reports whether the arguments leave the program to standard
// input: none at all, or only "-" or options.
func stdinProgram(args []field) bool {
	for _, a := range args {
		if a.text != "-" && !strings.HasPrefix(a.text, "-") {
			return false
		}
	}
	return true
}

// scan walks the arguments until the code is found or the options end.
func (s *interpScan) scan(args []field) {
	for i := 0; i < len(args); {
		next, more := s.step(args, i)
		if !more || s.viaFile {
			return
		}
		i = next
	}
}

// step reads the word at args[i]. It returns the index of the next word to
// read and whether reading goes on.
func (s *interpScan) step(args []field, i int) (int, bool) {
	f := args[i]
	t := f.text
	if f.dyn {
		s.dynamicOperand(t)
		return i, false
	}
	if s.spec.firstOperand && (t == "" || t[0] != '-') {
		s.codes = append(s.codes, t)
		s.inline = true
		return i, false
	}
	if len(t) < 2 || t[0] != '-' {
		return i, false
	}
	return s.option(args, i)
}

// option reads the option at args[i], with the word it consumes.
func (s *interpScan) option(args []field, i int) (int, bool) {
	t := args[i].text
	switch {
	case s.isCodeOption(t) && i+1 < len(args):
		code := args[i+1]
		s.dynamic = s.dynamic || code.dyn || code.glob
		s.codes = append(s.codes, code.text)
		s.inline = true
		return i + 2, s.spec.accumulate
	case s.spec.fileFlag != "" && t == s.spec.fileFlag:
		s.viaFile = true
		return i, false
	case s.spec.withArg[t]:
		return i + 2, true
	}
	return i + 1, true
}

// dynamicOperand handles a word that cannot be resolved. Only an unresolved
// program operand (awk) counts as code, it is kept as written.
func (s *interpScan) dynamicOperand(text string) {
	if len(s.codes) == 0 && s.spec.firstOperand {
		s.dynamic = true
		s.inline = true
		s.codes = append(s.codes, text)
	}
}

// isCodeOption reports whether t is an option whose next word is code, either
// listed or a cluster of letters that ends in a code letter (perl -ne).
func (s *interpScan) isCodeOption(t string) bool {
	if s.spec.flags[t] {
		return true
	}
	return s.spec.last != "" && !strings.HasPrefix(t, "--") &&
		strings.ContainsRune(s.spec.last, rune(t[len(t)-1])) && isLetters(t[1:])
}

func isLetters(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return s != ""
}
