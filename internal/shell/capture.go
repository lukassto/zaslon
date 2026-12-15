package shell

import "mvdan.cc/sh/v3/syntax"

// Capture says that a variable holds the output of one simple command, as in
// tmp=$(mktemp -d), so a caller can tell what a later $tmp stands for.
type Capture struct {
	// Name is the variable.
	Name string
	// Index is the command in Analysis.Commands whose output the variable holds.
	Index int
	// Sole is true when nothing else on the line can change the variable: no
	// other assignment, loop, read or unset of it, no eval or source that could
	// write anything, and no nameref. Only then does the variable hold that
	// output at every later command. The line itself says nothing about the
	// variable before the assignment.
	Sole bool
}

// writeLog counts the writes to every variable of one analysis, whichever scope
// they happen in, so that a capture can be told apart from a variable that is
// assigned twice. forgot is set by eval and source, which may write anything.
type writeLog struct {
	writes map[string]int
	forgot bool
}

func newWriteLog() *writeLog { return &writeLog{writes: map[string]int{}} }

// pendingCapture is a capture before the whole line was seen.
type pendingCapture struct {
	name  string
	index int
}

// noteCapture records name as the output of the single command that the
// assignment a added to the analysis since first. Only a value that is exactly
// one command substitution, quoted or not, with one simple command inside.
func (b *builder) noteCapture(a *syntax.Assign, name string, first int) {
	if a.Value == nil || a.Append || a.Array != nil || a.Index != nil || len(b.a.Commands)-first != 1 {
		return
	}
	if b.a.Commands[first].Sub != "cmdsubst" || !onlyCmdSubst(a.Value.Parts) {
		return
	}
	b.captures = append(b.captures, pendingCapture{name: name, index: first})
}

func onlyCmdSubst(parts []syntax.WordPart) bool {
	if len(parts) != 1 {
		return false
	}
	switch p := parts[0].(type) {
	case *syntax.CmdSubst:
		return true
	case *syntax.DblQuoted:
		return onlyCmdSubst(p.Parts)
	}
	return false
}

// finishCaptures turns the pending captures into the result, deciding Sole
// from the write log once the whole line is known.
func (b *builder) finishCaptures() {
	for _, p := range b.captures {
		sole := !b.log.forgot && !b.namerefSeen && b.log.writes[p.name] == 1
		b.a.Captures = append(b.a.Captures, Capture{Name: p.name, Index: p.index, Sole: sole})
	}
}
