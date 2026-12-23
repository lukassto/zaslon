package shell

import "strings"

// Redirect is one redirection of a command.
type Redirect struct {
	// Op is the operator as written: "<", ">", ">>", ">|", "<>", "<&", ">&",
	// "&>", "&>>", "<<", "<<-" or "<<<".
	Op string
	// FD is the file descriptor prefix ("2", or "{name}" for a named one), or
	// empty when none was written.
	FD string
	// Target is the resolved target word, or the word as written when it is
	// Dynamic. For heredocs it is the delimiter word.
	Target string
	// Dynamic is true when the target cannot be resolved statically.
	Dynamic bool
	// Body is the text of a heredoc or here-string. It is never executed by
	// the analysis, but when it feeds a shell the shell script in it is
	// analysed as additional commands. Parts that cannot be resolved are kept
	// as written.
	Body string
	// BodyDynamic is true when Body contains an expansion that was not
	// resolved (an unquoted heredoc with $VAR or $(...) in it).
	BodyDynamic bool
}

// WrapperOption is one option of a wrapper, normalised: "--as admin",
// "--as=admin" and, for an option the wrapper table lists with a value, "-uroot"
// all give the same Flag and Value. A value that was not resolved is kept as
// written.
type WrapperOption struct {
	// Wrapper is the name of the wrapper the option belongs to.
	Wrapper string
	// Flag is the option as written, without its value.
	Flag string
	// Value is the value of the option, and HasValue tells an empty value from
	// none.
	Value    string
	HasValue bool
}

// Normal returns the option as "--flag=value", or "--flag" without a value.
func (o WrapperOption) Normal() string {
	if !o.HasValue {
		return o.Flag
	}
	return o.Flag + "=" + o.Value
}

// Command is one simple command with everything resolved that can be resolved.
type Command struct {
	// Name is the basename of the resolved command word ("rm" for /bin/rm,
	// "\rm", 'r'm, $'rm'), or "" when it cannot be resolved. Wrappers are
	// already unwrapped, so Name is the command that finally runs.
	Name string
	// Path is the command word as resolved (it may contain a directory), or ""
	// when unresolvable.
	Path string
	// Args are the statically resolved arguments. An argument that cannot be
	// resolved is kept as written and its index is listed in DynamicArgs.
	Args []string
	// DynamicArgs lists the indices of Args that depend on something unknown
	// (variables from outside, command substitution, positional parameters).
	DynamicArgs []int
	// GlobArgs lists the indices of Args that contain an unquoted glob
	// character. The text is kept as written, the files it matches are unknown.
	GlobArgs []int
	// Redirects are the redirections of this command. The redirections of a
	// compound command ({ ...; } > f) are copied onto every command inside it.
	Redirects []Redirect
	// Wrappers is the chain this command was unwrapped from, outermost first,
	// for example ["sudo", "env"] or ["bash -c"].
	Wrappers []string
	// WrapperOpts are the options that each wrapper in Wrappers was given
	// before its command, in the order written, for every layer of the chain.
	WrapperOpts []WrapperOption
	// Interpreter names the foreign language when Name is an interpreter that
	// was given code on the command line (python, node, perl, ruby, php, lua,
	// osascript, awk, ...). The code is not parsed.
	Interpreter string
	// Code is the code string given to Interpreter, or "".
	Code string
	// CodeBlock is true when all of Code came from the bodies of heredocs
	// (<< and <<-), a block that the transcript shows in full, and not from a
	// word of the command line (-c, -e, a here-string).
	CodeBlock bool
	// CodeMasked is Code with the text of string literals and comments
	// replaced by spaces, see [maskLang]. It is "" when the language has no
	// tokenizer, when the code cannot be tokenized safely or when the code is
	// dynamic; a caller then judges Code itself.
	CodeMasked string
	// Assigns are the prefix assignments of this command (NAME=value) and the
	// assignments given to env. Values that cannot be resolved are kept as
	// written.
	Assigns []string
	// UnknownAssigns are the names of the assignments of this command (prefix,
	// bare, or an argument of export and declare) whose value holds an
	// expansion that cannot be resolved, other than the old value of the
	// variable itself ($PATH in PATH=$X:$PATH). The text in Assigns keeps such
	// an expansion as written.
	UnknownAssigns []string
	// Dirs are the directories that wrappers moved this command to, as
	// written (env -C DIR, sudo -D DIR), so that a caller can tell where the
	// command runs. DirDynamic is true when one of them could not be resolved.
	Dirs       []string
	DirDynamic bool
	// StdinArgs is true when the command was run by xargs, which appends
	// arguments read from standard input.
	StdinArgs bool
	// Sub is "cmdsubst" or "procsubst" when the command sits inside a command
	// or process substitution, and "" otherwise.
	Sub string
	// Dynamic is true when the command word, the code it executes, or a
	// redirect target could not be resolved statically. Plain arguments that
	// cannot be resolved are not enough, they are listed in DynamicArgs so the
	// caller can decide per command.
	Dynamic bool
	// Pipeline is the index into Analysis.Pipelines.
	Pipeline int
	// Position is the position within the pipeline. All commands inside one
	// compound element of a pipeline share its position.
	Position int
	// Raw is the source text of the simple command, capped at Limits.MaxRaw bytes (4096 by default). For
	// commands found inside a parsed string it is relative to that string.
	Raw string
}

// Analysis is the structured view of one command line.
type Analysis struct {
	// Commands are all simple commands in source order, including those inside
	// substitutions, subshells, function bodies and parsed strings. Inner
	// substitutions come before the command that uses them.
	Commands []Command
	// Captures lists the variables that hold the output of one command of this
	// line, see [Capture].
	Captures []Capture
	// Pipelines holds, per pipeline, the indices into Commands in pipe order.
	// A single command is a pipeline of one.
	Pipelines [][]int
	// Reason is the text of a trailing "# reason: ..." comment on the command
	// line. It is claimed by the agent and therefore untrusted: control and
	// invisible characters are removed, it is trimmed and capped at Limits.MaxReason bytes (500 by default).
	Reason string
	// Dynamic is true when any command or redirect is dynamic, when the input
	// is unparseable, or when it is obscured.
	Dynamic bool
	// Unparseable is true on a syntax error or when a resource cap was hit.
	// Nothing else in the Analysis can be trusted then.
	Unparseable bool
	// Obscured is true when the input contains control, bidirectional or
	// invisible characters that can hide text from a human reviewer. Dynamic
	// is set too.
	Obscured bool
	// Notes explain Dynamic, Unparseable and Obscured in one short line each,
	// for "zaslon explain". They never contain the command text.
	Notes []string
	// RedirectNote is the note that explains a redirect target that cannot be
	// resolved, or "" when no target was unknown. A caller that asks because
	// of such a target names this cause and not the first note.
	RedirectNote string
}

// IsDescriptor reports whether the redirect duplicates or closes a file
// descriptor (2>&1, >&2, 3<&0, 2>&-, 1>&3-) instead of naming a file. The
// operators ">&" and "<&" also take a file name (>& out writes the file out),
// so only a target of digits, "-", or digits followed by "-" is a descriptor.
func (r Redirect) IsDescriptor() bool {
	if !isDup(r.Op) || r.Dynamic {
		return false
	}
	t := strings.TrimSuffix(r.Target, "-")
	if t == "" {
		return r.Target == "-"
	}
	return strings.Trim(t, "0123456789") == ""
}
