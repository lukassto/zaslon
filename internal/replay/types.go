package replay

import (
	"context"
	"io"
	"io/fs"
	"time"
)

// Verdict names of a decision, the same strings the hook answers with.
const (
	VerdictAllow = "allow"
	VerdictAsk   = "ask"
	VerdictDeny  = "deny"
)

// EventKind tells a tool call from the result of one.
type EventKind int

// Event kinds.
const (
	EventCall EventKind = iota
	EventResult
)

// Event is one thing a transcript line says. A line can carry several.
type Event struct {
	Kind EventKind
	// ID pairs a call with its result. It may be empty.
	ID      string
	Session string
	Tool    string
	Cwd     string
	Input   map[string]any
	// Output is the tool result text of an EventResult.
	Output string
	At     time.Time
}

// Parser turns the lines of one transcript file into events. An instance
// belongs to one file: it may remember the session id and working directory
// that an earlier line announced.
type Parser interface {
	// Decode returns the events of one line, none for a line it does not know.
	Decode(line []byte) []Event
}

// Format is one transcript format.
type Format struct {
	// Name is the value of the --agent flag.
	Name string
	// Root is the default directory below the home directory.
	Root string
	// Match says whether a file name belongs to this format when the format
	// is chosen automatically.
	Match func(base string) bool
	// New creates the parser of one file.
	New func() Parser
}

// FS is the read-only file access of a replay.
type FS interface {
	Open(name string) (io.ReadCloser, error)
	ReadDir(name string) ([]fs.DirEntry, error)
	Stat(name string) (fs.FileInfo, error)
}

// Call is one tool call as the evaluator sees it.
type Call struct {
	Tool string
	Cwd  string
	// Project is the first working directory of the session, which is where
	// the host would have been started.
	Project string
	Input   map[string]any
}

// Decision is the evaluator's answer for a call.
type Decision struct {
	Verdict string
	Rule    string
}

// Evaluator starts the judgement of one session. Each session begins with a
// clean taint state, and a session never outlives its file.
type Evaluator interface {
	Begin() Session
}

// Session judges the calls of one transcript in order.
type Session interface {
	// Pre decides about a call as the PreToolUse hook would.
	Pre(ctx context.Context, c Call) Decision
	// Post feeds the result of an earlier call back, which is what raises taint.
	Post(ctx context.Context, c Call, output string)
}

// Options is everything Run needs.
type Options struct {
	Config  Config
	FS      FS
	Formats []Format
	// Agent is a format name or "auto".
	Agent string
	// Path is a file or directory. Empty means the default roots below Home.
	Path string
	Home string
	// RootOverrides maps a format name to an absolute transcript root that
	// replaces Home plus the default root. The CLI layer fills it from the
	// environment.
	RootOverrides map[string]string
	// Since drops calls before this time. The zero value keeps everything.
	Since time.Time
	// Project keeps only calls whose working directory lies below it.
	Project string
	Top     int
	Primary Evaluator
	// Compare is an optional second policy.
	Compare Evaluator
	// Redact removes secrets from text. It is applied to everything printed.
	Redact func(string) string
}
