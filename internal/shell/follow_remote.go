package shell

// skipOpts returns the index of the first word that is not an option or an
// option value.
func skipOpts(args []field, withArg nameSet) int {
	i := 0
	for i < len(args) {
		f := args[i]
		if f.dyn || f.glob {
			return i
		}
		if f.text == "--" {
			return i + 1
		}
		if !isOption(f.text) {
			break
		}
		i++
		if withArg[f.text] {
			i++
		}
	}
	return min(i, len(args))
}

func (b *builder) followSSH(fc *followCall) {
	i := skipOpts(fc.args, b.cfg.cmds.sshOpts)
	if i >= len(fc.args) {
		return
	}
	rest := fc.args[i+1:] // everything after the host runs remotely
	if len(rest) == 0 {
		return
	}
	if anyDynamic(rest) {
		b.markDynamic(fc.idx, noteSSHDynamic)
		return
	}
	b.runString(fc.idx, joinTexts(rest), child(fc.c, "ssh"), "")
}

// followWatch parses the command that watch runs. Without -x, watch hands the
// joined arguments to sh -c.
func (b *builder) followWatch(fc *followCall) {
	t := &b.cfg.cmds.watch
	i := skipOpts(fc.args, t.optsWithArg)
	rest := fc.args[i:]
	if len(rest) == 0 {
		return
	}
	if hasFlag(fc.args[:i], t.execFlags) {
		b.simpleCommand(rest, child(fc.c, "watch"), cmdInput{raw: b.raw(joinTexts(rest))})
		return
	}
	if anyDynamic(rest) {
		b.markDynamic(fc.idx, noteWatchDynamic)
		return
	}
	b.runString(fc.idx, joinTexts(rest), child(fc.c, "watch"), "")
}

// hasFlag reports whether one of the words is in flags.
func hasFlag(words []field, flags nameSet) bool {
	for _, f := range words {
		if flags[f.text] {
			return true
		}
	}
	return false
}

// followSu parses the string of "su -c".
func (b *builder) followSu(fc *followCall) {
	for i, f := range fc.args {
		if f.dyn || !b.cfg.cmds.suFlags[f.text] || i+1 >= len(fc.args) {
			continue
		}
		if anyDynamic(fc.args[i+1 : i+2]) {
			b.markDynamic(fc.idx, noteSuDynamic)
			return
		}
		b.runString(fc.idx, fc.args[i+1].text, child(fc.c, "su -c"), "")
		return
	}
}
