// Package data embeds the files that drive package secrets: engine limits, the
// credential path catalogue, the secret command table, name heuristics and the
// redaction rules. The files are the source of truth, the Go code only reads
// them, so changing behaviour such as a rule, a catalogue entry or a limit is a
// data change.
package data

import (
	"embed"
	"io/fs"
)

//go:embed *.yml *.json
var files embed.FS

// FS returns the embedded data directory as a read-only file system.
func FS() fs.FS { return files }
