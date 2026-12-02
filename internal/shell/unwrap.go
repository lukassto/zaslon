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
		if f.dyn || f.glob || !sc.take(spec, f.text, st) {
			break
		}
	}
	return sc
}

// take reads one word of the options. It reports false when the options end.
func (sc *optScan) take(spec *wrapperSpec, t string, st *unwrapped) bool {
	switch {
	case t == "--":
		sc.next++
		return false
	case spec.assigns && isAssignWord(t):
		st.assigns = append(st.assigns, t)
		sc.next++
	case isOption(t):
		sc.noCommand = sc.noCommand || spec.noCommand[t]
		sc.dynamic = sc.dynamic || spec.dynamicFlags[t]
		sc.next++
		if spec.withArg[t] {
			sc.next++
		}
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
	sc := scanWrapperOpts(&spec, args, st)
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
