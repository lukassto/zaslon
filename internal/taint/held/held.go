// Package held keeps the calls of a session that its taint held back, and the
// one-time releases the owner gives to single ones. The record is a sidecar
// file of the session ([Suffix]), so clearing or pruning the session removes
// it. The hook writes the held calls and uses up a release, the owner's
// command `zaslon taint release` writes a release. Nothing here decides a
// verdict: the caller checks that a call is one that taint held back, and
// that the call would be allowed without the taint, before it uses a release.
package held

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Suffix is the name of the per-session file. The taint store lists it as a
// sidecar suffix, and the self-protection pack lists it as guard state.
const Suffix = ".held.json"

const (
	// version is the format version of the record.
	version = 1
	// MaxEntries bounds the calls kept per session. The oldest go first.
	MaxEntries = 50
	// maxField bounds the tool and rule text of an entry.
	maxField = 128
	// hashLen is the length of a hex SHA-256.
	hashLen = 64
)

// ErrDamaged says that the file is not a record this build wrote.
var ErrDamaged = errors.New("held: the record of held calls is damaged")

// Entry is one call that taint held back. It keeps the hash of the input,
// never the input itself.
type Entry struct {
	// Hash is the hex SHA-256 of the call input, the input_sha256 of the audit.
	Hash string `json:"hash"`
	// Tool and Rule say what was held, for the owner's question.
	Tool string `json:"tool"`
	Rule string `json:"rule"`
	// At is the Unix second of the last denial.
	At int64 `json:"at"`
	// Until is the Unix second a release by the owner runs out, 0 for none.
	Until int64 `json:"until,omitempty"`
}

// Record is the content of the file.
type Record struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

// ID is the id of a held call: the SHA-256 of the session's file id and the
// input hash, in hex. The owner types its first characters. It differs between
// sessions, so the same command held in two sessions has two ids.
func ID(fileID, hash string) string {
	sum := sha256.Sum256([]byte(fileID + ":" + hash))
	return hex.EncodeToString(sum[:])
}

// Parse reads the file. Anything that this build did not write is an error,
// so a record that cannot be trusted never reads as "nothing was held".
func Parse(data []byte) (Record, error) {
	if data == nil {
		return Record{Version: version}, nil
	}
	var rec Record
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rec); err != nil || dec.More() || rec.Version != version || len(rec.Entries) > MaxEntries {
		return Record{}, ErrDamaged
	}
	if slices.ContainsFunc(rec.Entries, func(e Entry) bool { return !e.valid() }) {
		return Record{}, ErrDamaged
	}
	return rec, nil
}

// valid says whether the entry has the shape this build writes.
func (e Entry) valid() bool {
	return len(e.Hash) == hashLen && strings.Trim(e.Hash, "0123456789abcdef") == "" &&
		len(e.Tool) <= maxField && len(e.Rule) <= maxField && e.At > 0 && e.Until >= 0
}

// Encode is the file content of the record.
func (r Record) Encode() ([]byte, error) {
	r.Version = version
	if r.Entries == nil {
		r.Entries = []Entry{}
	}
	data, err := json.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("held: encode the record: %w", err)
	}
	return data, nil
}

// Live says whether a held call can still be released: it was held within the
// window, or the owner's release of it has not run out.
func (e Entry) Live(now time.Time, window time.Duration) bool {
	return e.Released(now) || now.Sub(time.Unix(e.At, 0)) < window
}

// Released says whether the owner's release of the call is in force.
func (e Entry) Released(now time.Time) bool {
	return e.Until > 0 && now.Before(time.Unix(e.Until, 0))
}

// Hold adds a held call, or renews the time of the one with the same hash.
// A release that is in force stays. Entries that left the window go, and
// the newest [MaxEntries] stay.
func (r Record) Hold(now time.Time, window time.Duration, e Entry) Record {
	e.At = now.Unix()
	out := make([]Entry, 0, len(r.Entries)+1)
	for _, old := range r.Entries {
		switch {
		case old.Hash == e.Hash:
			e.Until = old.Until
		case old.Live(now, window):
			out = append(out, old)
		}
	}
	out = append(out, e)
	if len(out) > MaxEntries {
		out = out[len(out)-MaxEntries:]
	}
	return Record{Version: version, Entries: out}
}

// Release marks the call with this hash as released until the given time. It
// reports false when the call is not in the record or left the window.
func (r Record) Release(now time.Time, window time.Duration, hash string, until time.Time) (Record, bool) {
	i := slices.IndexFunc(r.Entries, func(e Entry) bool { return e.Hash == hash })
	if i < 0 || !r.Entries[i].Live(now, window) {
		return r, false
	}
	out := slices.Clone(r.Entries)
	out[i].Until = until.Unix()
	return Record{Version: version, Entries: out}, true
}

// Revoke takes a release back.
func (r Record) Revoke(hash string) Record {
	out := slices.Clone(r.Entries)
	for i := range out {
		if out[i].Hash == hash {
			out[i].Until = 0
		}
	}
	return Record{Version: version, Entries: out}
}

// Consume uses up the release of the call with this hash. The entry goes, so a
// second call with the same input is held again. It reports false when no
// release is in force.
func (r Record) Consume(now time.Time, hash string) (Record, bool) {
	i := slices.IndexFunc(r.Entries, func(e Entry) bool { return e.Hash == hash && e.Released(now) })
	if i < 0 {
		return r, false
	}
	return Record{Version: version, Entries: slices.Delete(slices.Clone(r.Entries), i, i+1)}, true
}
