package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

// Names and limits of the own written file record. It is a small per-session
// file next to the taint state, so it is removed with the session.
const (
	// writtenSuffix is the per-session file of the record. The taint store
	// must list it as a sidecar suffix, and selfprotect lists it as guard state.
	writtenSuffix = ".written.json"
	// writtenVersion is the format version of the record.
	writtenVersion = 1
	// maxWrittenFiles bounds the files kept per session. The oldest go first.
	maxWrittenFiles = 200
	// maxWrittenPathBytes bounds one remembered path.
	maxWrittenPathBytes = 4096
	// maxWrittenFileBytes bounds the size of a file that is recorded or compared.
	// A bigger file taints on a read as before.
	maxWrittenFileBytes = 4 << 20
)

var errWrittenRecord = errors.New("app: the own written file record is damaged")

// writtenRecord is the content of the per-session file. The newest file is last.
type writtenRecord struct {
	Version int            `json:"version"`
	Files   []writtenEntry `json:"files"`
}

// writtenEntry is one file: its path with every link resolved, and the SHA-256
// of the content that the Write left in it.
type writtenEntry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// parseWrittenRecord reads the file. Anything that this build did not write is
// an error, because a record that cannot be trusted must not vouch for a file.
func parseWrittenRecord(data []byte) (writtenRecord, error) {
	var rec writtenRecord
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rec); err != nil || dec.More() {
		return writtenRecord{}, errWrittenRecord
	}
	if rec.Version != writtenVersion || len(rec.Files) > maxWrittenFiles {
		return writtenRecord{}, errWrittenRecord
	}
	for _, f := range rec.Files {
		if f.Path == "" || len(f.Path) > maxWrittenPathBytes || len(f.SHA256) != sha256.Size*2 {
			return writtenRecord{}, errWrittenRecord
		}
	}
	return rec, nil
}

// addWritten returns the record with the entry added. An entry for the same
// path is replaced. A damaged record is an error and stays as it is, so the
// reads of that session taint until the owner clears it.
func addWritten(old []byte, ent writtenEntry) ([]byte, error) {
	rec := writtenRecord{Version: writtenVersion}
	if old != nil {
		var err error
		if rec, err = parseWrittenRecord(old); err != nil {
			return nil, err
		}
	}
	rec.Files = slices.DeleteFunc(rec.Files, func(f writtenEntry) bool { return f.Path == ent.Path })
	rec.Files = append(rec.Files, ent)
	if len(rec.Files) > maxWrittenFiles {
		rec.Files = rec.Files[len(rec.Files)-maxWrittenFiles:]
	}
	out, err := json.Marshal(rec)
	if err != nil {
		return nil, fmt.Errorf("app: own written record: %w", err)
	}
	return out, nil
}

// hashText is the hex SHA-256 of the text.
func hashText(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// entryFor returns the entry of the file at path if it holds exactly content.
// The check that the disk has what the Write meant to write is what keeps a
// failed or altered write out of the record.
func (o *OwnWritten) entryFor(path, content string) (writtenEntry, bool) {
	if len(content) > maxWrittenFileBytes {
		return writtenEntry{}, false
	}
	resolved, ok := o.plainFile(path)
	if !ok || len(resolved) > maxWrittenPathBytes {
		return writtenEntry{}, false
	}
	want := hashText(content)
	if got, ok := o.fileHash(resolved); !ok || got != want {
		return writtenEntry{}, false
	}
	return writtenEntry{Path: resolved, SHA256: want}, true
}

// unchanged says whether the file at path is in the record under its resolved
// path, is a plain file and still has the recorded hash.
func (o *OwnWritten) unchanged(rec writtenRecord, path string) bool {
	resolved, ok := o.plainFile(path)
	if !ok {
		return false
	}
	for _, f := range rec.Files {
		if f.Path != resolved {
			continue
		}
		got, ok := o.fileHash(resolved)
		return ok && got == f.SHA256
	}
	return false
}

// plainFile returns the path with every link resolved when the file itself is
// a regular file and not a link. A link in a folder above is fine: the
// resolved path is what the record keys on, so a link that moved to another
// place gives another path and no match.
func (o *OwnWritten) plainFile(path string) (string, bool) {
	fi, err := o.FS.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return "", false
	}
	resolved, err := o.FS.EvalSymlinks(path)
	if err != nil {
		return "", false
	}
	if fi, err = o.FS.Lstat(resolved); err != nil || !fi.Mode().IsRegular() || fi.Size() > maxWrittenFileBytes {
		return "", false
	}
	return resolved, true
}

// fileHash hashes at most maxWrittenFileBytes of the file. A file that grew
// past the limit does not hash.
func (o *OwnWritten) fileHash(path string) (string, bool) {
	r, err := o.FS.Open(path)
	if err != nil {
		return "", false
	}
	defer func() { _ = r.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(r, maxWrittenFileBytes+1))
	if err != nil || n > maxWrittenFileBytes {
		return "", false
	}
	return hex.EncodeToString(h.Sum(nil)), true
}
