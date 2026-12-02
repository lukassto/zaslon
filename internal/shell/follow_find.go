package shell

// followFind records the commands of find -exec, -execdir, -ok and -okdir.
// find itself stays in the result, because -delete and -fprint are its own.
func (b *builder) followFind(fc *followCall) {
	t := &b.cfg.cmds.find
	args := fc.args
	for i := 0; i < len(args); i++ {
		if args[i].dyn || !t.execFlags[args[i].text] {
			continue
		}
		words, end := collectUntil(args, i+1, t.terminators)
		i = end
		if len(words) == 0 {
			continue
		}
		b.simpleCommand(words, child(fc.c, "find -exec"), cmdInput{raw: b.raw(joinTexts(words))})
	}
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
