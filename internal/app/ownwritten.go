package app

import (
	"io"
	"io/fs"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/taint"
)

// WrittenFS is the file system the own written file record looks at.
// [osfs.FS] satisfies it, tests pass fakes.
type WrittenFS interface {
	// Lstat describes a file and does not follow a symbolic link.
	Lstat(name string) (fs.FileInfo, error)
	// EvalSymlinks resolves every link of a path.
	EvalSymlinks(name string) (string, error)
	// Open opens a file for streaming reads.
	Open(name string) (io.ReadCloser, error)
}

// OwnWritten switches the setting taint.own_written_files on. Nil in [Deps]
// means off, and then nothing is recorded and every read of a file outside the
// project taints as before.
//
// Why this loosens little: the record only holds a file that this session
// wrote whole with the Write tool while it was below the untrusted tier, and
// that is still byte for byte what it wrote. Content that came from the network
// either tainted the session through the network source before the write
// (and is then not recorded), or reaches the file as the agent's own words,
// which the semi tier of a read would not have added anything to. A file that
// anything else touched since has another hash and taints as before.
type OwnWritten struct {
	FS WrittenFS
}

// ownWrittenFiles returns the session file store when the setting is on.
func (e *Evaluator) ownWrittenFiles() (SessionFiles, bool) {
	if e.d.OwnWritten == nil || e.d.OwnWritten.FS == nil {
		return nil, false
	}
	files, ok := e.d.Taint.(SessionFiles)
	return files, ok
}

// recordOwnWritten remembers a file that a Write of the session has just made
// below the untrusted tier. A failure only means that a later read taints
// as it does without the setting, so it is reported and changes nothing.
func (e *Evaluator) recordOwnWritten(in hook.Input) {
	if in.ToolName != toolWrite || in.SessionID == "" {
		return
	}
	files, ok := e.ownWrittenFiles()
	if !ok {
		return
	}
	call := BuildCall(in, e.d.Call)
	if len(call.Paths) != 1 {
		return
	}
	if _, outside := taint.ClassifyRead(call.Paths[0], call.ProjectDir); !outside {
		return // a file in the project never taints on a read
	}
	if st, err := e.d.Taint.Get(in.SessionID); err != nil || st.Tier >= taint.TierUntrusted {
		return
	}
	content, ok := in.ToolInput["content"].(string)
	if !ok {
		return
	}
	ent, ok := e.d.OwnWritten.entryFor(call.Paths[0], content)
	if !ok {
		return
	}
	e.report(files.UpdateSidecar(in.SessionID, writtenSuffix, func(old []byte) ([]byte, error) {
		return addWritten(old, ent)
	}))
}

// readsOwnWrittenFile says whether the file that a Read just read is a file
// of the record that is still unchanged. Any doubt is false, which keeps the
// taint of the read.
func (e *Evaluator) readsOwnWrittenFile(session, path string) bool {
	files, ok := e.ownWrittenFiles()
	if !ok || session == "" {
		return false
	}
	data, err := files.ReadSidecar(session, writtenSuffix)
	if err != nil {
		e.report(err)
		return false
	}
	if data == nil {
		return false
	}
	rec, err := parseWrittenRecord(data)
	if err != nil {
		e.report(err)
		return false
	}
	return e.d.OwnWritten.unchanged(rec, path)
}
