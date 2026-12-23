package shell

import "mvdan.cc/sh/v3/syntax"

// abortError unwinds the analysis when a resource cap is hit. It never leaves
// the package: guard turns it into an Unparseable result.
type abortError struct{ id noteID }

// builder holds the state of one Analyze call.
type builder struct {
	*state
	cfg      *config
	lim      *Limits
	handlers map[followKind]followHandler
	a        *Analysis
	src      string
	// visited makes sure a substitution is analysed once even when brace
	// expansion shares its syntax nodes between words.
	visited map[syntax.Node]bool
	// found holds, per pipeline element, the files a find there selects, so
	// that xargs in the next element gets them as its arguments.
	found    map[[2]int][]field
	strDepth int
	depth    int
}

// state is shared by the builders of nested strings, which each have their
// own source text but contribute to one budget and one list of notes.
type state struct {
	notes      *notebook
	work       int
	parseBytes int
	// ifsTouched is set once the line assigns IFS. From then on the result of
	// any unquoted expansion splits unpredictably.
	ifsTouched bool
	// namerefSeen is set once the line declares a nameref. A later assignment
	// may then write to any variable, so assignments stop being tracked.
	namerefSeen bool
	// unrolled counts the loop iterations that were analysed one by one, over
	// the whole analysis including nested strings.
	unrolled int
	// log counts the writes to variables and captures lists the variables that
	// hold the output of one command, see Capture.
	log      *writeLog
	captures []pendingCapture
	// funcs holds the names of the functions the line defines. A call runs
	// the body in the current shell, which may assign any variable.
	funcs map[string]bool
}

// ctx is the position of the code being analysed.
type ctx struct {
	// pipe and pos place a command in a pipeline. pipe is -1 outside any
	// pipeline element, then every command opens a pipeline of its own.
	pipe, pos int
	// chain is the wrapper chain handed down by time, eval, bash -c and the
	// like.
	chain []string
	// wopts are the options of the wrappers in chain, handed down with it.
	wopts []WrapperOption
	// sub is "cmdsubst" or "procsubst" inside such a substitution.
	sub string
	// cond is non-zero when the code runs only on some paths.
	cond int
	sc   *scope
}

func newBuilder(az *Analyzer, an *Analysis, src string) *builder {
	return &builder{
		state:    &state{notes: newNotebook(az.cfg.limits.MaxNotes), log: newWriteLog(), funcs: map[string]bool{}},
		cfg:      az.cfg,
		lim:      &az.cfg.limits,
		handlers: az.handlers,
		a:        an,
		src:      src,
		visited:  map[syntax.Node]bool{},
		found:    map[[2]int][]field{},
	}
}

// guard runs fn and turns every panic into an Unparseable result. A resource
// cap unwinds through abortError, anything else is a bug, and a bug must make
// the caller ask instead of crashing the guard or letting a command through.
func (b *builder) guard(fn func()) {
	defer func() {
		if r := recover(); r != nil {
			if ab, ok := r.(abortError); ok {
				b.note(ab.id)
			} else {
				b.note(noteInternalError)
			}
			b.a.Unparseable = true
		}
	}()
	fn()
}

// note records the explanation with the given id once.
func (b *builder) note(id noteID) {
	b.notes.add(b.cfg.notes[id])
}

// abort unwinds to guard, which marks the result Unparseable.
func (b *builder) abort(id noteID) {
	panic(abortError{id: id})
}

// raw clips source text for Command.Raw.
func (b *builder) raw(s string) string { return capBytes(s, b.lim.MaxRaw) }

// markDynamic flags a command whose execution cannot be followed.
func (b *builder) markDynamic(idx int, id noteID) {
	b.a.Commands[idx].Dynamic = true
	b.note(id)
}
