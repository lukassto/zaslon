package bundle

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// FormatVersion is the version of the bundle layout, kept in the "version"
// field. It belongs to the code that writes and reads it. A reader refuses
// every version it does not know, newer or older, because a bundle is checked
// by the rules of its own version or not at all.
const FormatVersion = 1

// Document is the whole bundle: one JSON object in a single file. Writing it
// is deterministic, and a reader requires the file to be byte for byte what
// the writer would produce for the parsed value, so there is exactly one
// valid spelling of every bundle and no byte of it is free to change.
type Document struct {
	Format   string   `json:"format"`
	Version  int      `json:"version"`
	Manifest Manifest `json:"manifest"`
	// Anchors are the stored lines of the anchors that cover the excerpt.
	Anchors []json.RawMessage `json:"anchors"`
	// Records are the chain from the first shown entry to the anchored head.
	Records []Record `json:"records"`
	// Digest is the SHA-256 of the document written with an empty digest. It
	// catches every accidental change, including one of the manifest, which no
	// proof covers. It is no signature: anyone can recompute it.
	Digest string `json:"digest"`
}

// Manifest describes the bundle for a reader. The verifier recomputes every
// number and hash in it from the records and the anchor and refuses a
// difference. Created, ZaslonVersion and Filter are the exporter's own words:
// nothing proves them.
type Manifest struct {
	Created       string            `json:"created"`
	ZaslonVersion string            `json:"zaslon_version,omitempty"`
	Filter        map[string]string `json:"filter,omitempty"`
	// FirstIndex and LastIndex are the 1-based chain positions of the first
	// and the last record. The anchor fixes them: its count is LastIndex.
	FirstIndex int `json:"first_index"`
	LastIndex  int `json:"last_index"`
	// Entries is how many records show their entry, Omitted how many are only
	// a commitment to an entry that is not shown.
	Entries int `json:"entries"`
	Omitted int `json:"omitted"`
	// FirstTime and LastTime are the times of the first and the last shown entry.
	FirstTime string `json:"first_time"`
	LastTime  string `json:"last_time"`
	// FirstPrev is the hash of the entry before the first record, or the
	// genesis value when the first record starts the chain.
	FirstPrev string `json:"first_prev"`
	// Head is the hash of the last record, which the anchor must state.
	Head string `json:"head"`
}

// Record is one chain position: either the stored line of an entry, or the
// commitment to an entry that the exporter did not select.
type Record struct {
	// Entry is the stored line of the entry, exactly as in the audit log.
	Entry json.RawMessage `json:"entry,omitempty"`
	Link  *Link           `json:"link,omitempty"`
}

// Link is the audit.Commitment of an entry that is not shown.
type Link struct {
	State []byte `json:"state"`
	Tail  []byte `json:"tail"`
}

// encode returns the bundle file: the compact JSON of the document and a newline.
func encode(d Document) ([]byte, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return nil, fmt.Errorf("bundle: encode: %w", err)
	}
	return append(raw, '\n'), nil
}

// digest returns the digest the document must carry.
func digest(d Document) (string, error) {
	d.Digest = ""
	raw, err := json.Marshal(d)
	if err != nil {
		return "", fmt.Errorf("bundle: encode: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// Encode seals d with its digest and returns the bundle file.
func Encode(d Document) ([]byte, error) {
	sum, err := digest(d)
	if err != nil {
		return nil, err
	}
	d.Digest = sum
	return encode(d)
}

// decode parses the file strictly: unknown fields are refused, and the bytes
// must be exactly the canonical encoding of the parsed value.
func decode(data []byte) (Document, string) {
	var d Document
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return Document{}, ProblemParse
	}
	again, err := encode(d)
	if err != nil || !bytes.Equal(again, data) {
		return Document{}, ProblemCanonical
	}
	return d, ""
}
