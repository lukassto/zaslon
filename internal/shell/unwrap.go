package shell

import "strings"

// isAssignWord reports whether t looks like NAME=value.
func isAssignWord(t string) bool {
	i := strings.IndexByte(t, '=')
	return i > 0 && validName(t[:i])
}

// isOption reports whether t is an option word: a dash and something more.
func isOption(t string) bool { return len(t) > 1 && t[0] == '-' }

// optScan is the result of reading the options of a wrapper.
type optScan struct {
	// next is the index of the first word after the options.
	next int
	// noCommand and dynamic are set when an option of the matching table was
	// seen.
	noCommand, dynamic bool
}

// scanWrapperOpts reads the options (and, for some wrappers, assignments)
// that precede the wrapped command.
func scanWrapperOpts(spec *wrapperSpec, args []field, st *unwrapped) optScan {
	var sc optScan
	for sc.next < len(args) {
		f := args[sc.next]
		if f.dyn || f.glob || !sc.take(spec, args, f.text, st) {
			break
		}
	}
	return sc
}

// take reads one word of the options. It reports false when the options end.
func (sc *optScan) take(spec *wrapperSpec, args []field, t string, st *unwrapped) bool {
	switch {
	case t == "--":
		sc.next++
		return false
	case spec.assigns && isAssignWord(t):
		st.assigns = append(st.assigns, t)
		sc.next++
	case isOption(t):
		spec.recordOption(args, sc.next, st)
		sc.noCommand = sc.noCommand || spec.noCommand[t]
		sc.dynamic = sc.dynamic || spec.dynamicFlags[t]
		sc.next++
		if spec.withArg[t] || spec.assignFlags[t] || spec.dirFlags[t] {
			if spec.assignFlags[t] && sc.next < len(args) {
				spec.recordAssign(args[sc.next], st)
			}
			if spec.dirFlags[t] && sc.next < len(args) {
				recordDir(args[sc.next], st)
			}
			sc.next++
		}
		spec.recordAssignForm(t, st)
		spec.recordDirForm(t, st)
	default:
		return false
	}
	return true
}

// unwrapOne peels one wrapper. It reports false when name is not a wrapper,
// when no command follows (sudo -v), or when the wrapper is used in a mode
// that does not run a command (command -v).
func (b *builder) unwrapOne(name string, args []field, st *unwrapped) ([]field, string, bool) {
	spec, ok := b.cfg.wrappers[name]
	if !ok {
		return nil, "", false
	}
	// The options are kept only for a wrapper that was followed: a program
	// that turns out to be the command itself has no wrapper options.
	n, prev := len(st.wopts), st.cur
	st.cur = name
	rest, label, ok := b.unwrapSpec(&spec, args, st)
	if !ok {
		st.wopts = st.wopts[:n]
	}
	st.cur = prev
	return rest, label, ok
}

// unwrapSpec is unwrapOne for a known wrapper.
func (b *builder) unwrapSpec(spec *wrapperSpec, args []field, st *unwrapped) ([]field, string, bool) {
	name := st.cur
	if spec.separator {
		rest, ok := spec.afterSeparator(args)
		if ok {
			spec.separatorFlags(args[:len(args)-len(rest)-1], st)
		}
		return rest, name, ok
	}
	args, ok := spec.enter(args, st)
	if !ok {
		return nil, "", false
	}
	sc := scanWrapperOpts(spec, args, st)
	i := min(sc.next+spec.positional, max(len(args), sc.next))
	if sc.noCommand {
		return nil, "", false
	}
	if sc.dynamic {
		st.dynamic = true
		b.note(spec.dynamicNote)
		return nil, "", false
	}
	st.stdinArgs = st.stdinArgs || spec.stdinArgs
	if i >= len(args) {
		st.stdinArgs = false
		return nil, "", false
	}
	return args[i:], name, true
}

// enter strips the options and the required first word that precede the
// options of the command. A program with a sub-command only wraps when that
// word follows its options, so "tool get x" stays an ordinary command.
func (spec *wrapperSpec) enter(args []field, st *unwrapped) ([]field, bool) {
	if spec.subcommand == "" {
		return args, true
	}
	scratch := unwrapped{cur: st.cur}
	sc := scanWrapperOpts(spec, args, &scratch)
	if sc.next >= len(args) || args[sc.next].dyn || args[sc.next].glob || args[sc.next].text != spec.subcommand {
		return nil, false
	}
	st.assigns = append(st.assigns, scratch.assigns...)
	st.wopts = append(st.wopts, scratch.wopts...)
	return args[sc.next+1:], true
}

// afterSeparator returns the command words of a wrapper whose command starts
// after the first "--". The words before it are skipped whatever they are, so
// an option that the table does not know cannot hide the command. Without a "--" nothing runs
// that could be followed, and the program stays an ordinary command.
func (spec *wrapperSpec) afterSeparator(args []field) ([]field, bool) {
	sep := -1
	for i, f := range args {
		if !f.dyn && !f.glob && f.text == "--" {
			sep = i
			break
		}
	}
	if sep < 0 || !spec.hasSubcommand(args[:sep]) {
		return nil, false
	}
	rest := args[sep+1:]
	i := min(spec.positional, len(rest))
	if i >= len(rest) {
		return nil, false
	}
	return rest[i:], true
}

// hasSubcommand reports whether the required first word is among words. Any
// position counts, which follows more commands rather than fewer.
func (spec *wrapperSpec) hasSubcommand(words []field) bool {
	if spec.subcommand == "" {
		return true
	}
	for _, f := range words {
		if !f.dyn && !f.glob && f.text == spec.subcommand {
			return true
		}
	}
	return false
}

// recordAssign keeps the value of an assign flag when it reads NAME=value. A
// value that is not resolved is kept as written, like every other assignment.
func (spec *wrapperSpec) recordAssign(f field, st *unwrapped) {
	if isAssignWord(f.text) {
		st.assigns = append(st.assigns, f.text)
	}
}

// recordAssignForm handles the --flag=NAME=value spelling of an assign flag.
func (spec *wrapperSpec) recordAssignForm(t string, st *unwrapped) {
	name, value, ok := strings.Cut(t, "=")
	if ok && spec.assignFlags[name] && isAssignWord(value) {
		st.assigns = append(st.assigns, value)
	}
}

// recordDir keeps the value of a directory flag. A value that is not resolved
// makes the directory unknown.
func recordDir(f field, st *unwrapped) {
	if f.dyn || f.glob {
		st.dirDynamic = true
		return
	}
	st.dirs = append(st.dirs, f.text)
}

// recordDirForm handles the spellings of a directory flag that carry the value
// in the same word: --chdir=DIR and -CDIR.
func (spec *wrapperSpec) recordDirForm(t string, st *unwrapped) {
	if name, value, ok := strings.Cut(t, "="); ok && spec.dirFlags[name] {
		st.dirs = append(st.dirs, value)
		return
	}
	if len(t) > 2 && t[1] != '-' && spec.dirFlags[t[:2]] {
		st.dirs = append(st.dirs, t[2:])
	}
}

// separatorFlags records the options, the assign flags and the directory flags
// among the words before the separator, where the words are skipped without
// being read one by one.
func (spec *wrapperSpec) separatorFlags(words []field, st *unwrapped) {
	for i := 0; i < len(words); i++ {
		if f := words[i]; !f.dyn && !f.glob && isOption(f.text) && f.text != "--" {
			i += spec.recordOption(words, i, st)
		}
	}
	for i, f := range words {
		if f.dyn || f.glob {
			continue
		}
		spec.recordAssignForm(f.text, st)
		spec.recordDirForm(f.text, st)
		if spec.assignFlags[f.text] && i+1 < len(words) {
			spec.recordAssign(words[i+1], st)
		}
		if spec.dirFlags[f.text] && i+1 < len(words) {
			recordDir(words[i+1], st)
		}
	}
}

// takesValue reports whether the table says the option consumes the next word:
// every option the table lists with a value counts, never a name that is
// built into the code.
func (spec *wrapperSpec) takesValue(flag string) bool {
	return spec.withArg[flag] || spec.assignFlags[flag] || spec.dirFlags[flag]
}

// validOptionName reports whether name can be the flag of a NAME=VALUE option
// word. A lone dash, the end-of-options marker "--" and a name with three or
// more dashes are not flag names, so "--=x" is kept whole as an unknown flag
// without a value: splitting it would report the separator as an option with
// a value, which no shell does, and the unresolved word stays visible to rules.
func validOptionName(name string) bool {
	return len(name) > 1 && name != "--" && !strings.HasPrefix(name, "---")
}

// recordOption normalises the option at words[i] and adds it to the options of
// the wrapper being read. It returns how many following words it consumed as
// the value. Dynamic words are kept as written, so a rule on the value sees
// the text the agent wrote.
func (spec *wrapperSpec) recordOption(words []field, i int, st *unwrapped) int {
	t := words[i].text
	opt := WrapperOption{Wrapper: st.cur, Flag: t}
	used := 0
	switch name, value, ok := strings.Cut(t, "="); {
	case ok && validOptionName(name):
		opt.Flag, opt.Value, opt.HasValue = name, value, true
	case spec.takesValue(t):
		if i+1 < len(words) {
			opt.Value, opt.HasValue, used = words[i+1].text, true, 1
		}
	case len(t) > 2 && t[1] != '-' && spec.takesValue(t[:2]):
		opt.Flag, opt.Value, opt.HasValue = t[:2], t[2:], true
	}
	st.wopts = append(st.wopts, opt)
	return used
}

// optsCopy returns a copy of opts, so that contexts never share a backing
// array.
func optsCopy(opts []WrapperOption) []WrapperOption {
	if len(opts) == 0 {
		return nil
	}
	return append([]WrapperOption(nil), opts...)
}
