package shell

import "strings"

// followFind records the commands of find -exec, -execdir, -ok and -okdir.
// find itself stays in the result, because -delete and -fprint are its own.
// The files that the name tests of find select stand in for {} in such a
// command, and they are kept for an xargs in the next element of the pipeline,
// so `find ~ -name id_rsa -exec cat {} +` and `find ~ -name id_rsa | xargs cat`
// are judged like `cat ~/**/id_rsa`.
func (b *builder) followFind(fc *followCall) {
	t := &b.cfg.cmds.find
	args := fc.args
	found := b.findSelects(args)
	if fc.c.pipe >= 0 && len(found) > 0 {
		b.found[[2]int{fc.c.pipe, fc.c.pos}] = found
	}
	for i := 0; i < len(args); i++ {
		if args[i].dyn || !t.execFlags[args[i].text] {
			continue
		}
		words, end := collectUntil(args, i+1, t.terminators)
		i = end
		if len(words) == 0 {
			continue
		}
		b.simpleCommand(fillBraces(words, found), child(fc.c, "find -exec"), cmdInput{raw: b.raw(joinTexts(words))})
	}
}

// findSelects returns the files the name tests of a find select below each
// starting point, as glob fields: dir/**/name. It returns nothing when a
// starting point or a name is not known, or when there is no name test. A name
// that starts with a wildcard (`*.log`) only filters by extension and could be
// any file at any depth, so it selects nothing here: a glob that wide would
// overlap with every pattern of the credential catalogue. A name that starts
// with a literal (`id_rsa*`, `credentials`, `.git`) names a kind of file.
func (b *builder) findSelects(args []field) []field {
	dirs, rest, ok := findStarts(args)
	if !ok {
		return nil
	}
	names, ok := b.findNames(rest)
	if !ok {
		return nil
	}
	var out []field
	for _, n := range names {
		for _, d := range dirs {
			out = append(out, field{text: d + "/**/" + n, glob: true})
		}
	}
	return out
}

// findStarts returns the starting points of a find, "." when none is given,
// and the words of the expression after them. ok is false when a starting
// point is not known.
func findStarts(args []field) (dirs []string, rest []field, ok bool) {
	i := 0
	for ; i < len(args) && !findExprStart(args[i].text); i++ {
		if args[i].dyn {
			return nil, nil, false
		}
		dirs = append(dirs, strings.TrimRight(args[i].text, "/"))
	}
	if len(dirs) == 0 {
		dirs = []string{"."}
	}
	return dirs, args[i:], true
}

// findNames returns the values of the name tests that start with a literal.
// ok is false when a value is not known.
func (b *builder) findNames(expr []field) (names []string, ok bool) {
	t := &b.cfg.cmds.find
	for i := 0; i < len(expr)-1; i++ {
		if expr[i].dyn || !t.nameFlags[expr[i].text] {
			continue
		}
		name := expr[i+1]
		i++
		if name.dyn {
			return nil, false
		}
		if strings.IndexAny(name.text, "*?[") != 0 {
			names = append(names, name.text)
		}
	}
	return names, true
}

// findExprStart reports the first word of the expression of find, which ends
// the list of starting points: an option, a test or an operator.
func findExprStart(s string) bool {
	return strings.HasPrefix(s, "-") || s == "(" || s == "!" || s == ")" || s == ","
}

// fillBraces replaces a word that is exactly {} with the selected files.
func fillBraces(words, found []field) []field {
	if len(found) == 0 {
		return words
	}
	out := make([]field, 0, len(words)+len(found))
	for _, w := range words {
		if !w.dyn && w.text == "{}" {
			out = append(out, found...)
			continue
		}
		out = append(out, w)
	}
	return out
}

// collectUntil returns the words from index from up to a terminator, and the
// index of the terminator (or len(args) when there is none).
func collectUntil(args []field, from int, terminators nameSet) ([]field, int) {
	var words []field
	j := from
	for ; j < len(args); j++ {
		if !args[j].dyn && terminators[args[j].text] {
			break
		}
		words = append(words, args[j])
	}
	return words, j
}
