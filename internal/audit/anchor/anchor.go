package anchor

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

// Anchor is one checkpoint of the audit log. Hash covers every other field
// except Sig, and Sig signs the raw bytes of Hash, so a change of any field
// breaks the anchor and, through Prev, every later anchor.
type Anchor struct {
	Version int `json:"v"`
	// Time is UTC.
	Time string `json:"time"`
	// Count is the number of entries of the log when the anchor was made.
	Count int `json:"count"`
	// Head is the hash of entry number Count.
	Head string `json:"head"`
	// Prev is the Hash of the previous anchor of the same store, or the
	// genesis value for the first one.
	Prev string `json:"prev"`
	// Pub is the hex ed25519 public key that signed, empty for an unsigned anchor.
	Pub  string `json:"pub,omitempty"`
	Hash string `json:"hash"`
	Sig  string `json:"sig,omitempty"`
}

// ComputeHash returns the hex SHA-256 over the canonical JSON of a without Hash and Sig.
func (a Anchor) ComputeHash() string {
	a.Hash, a.Sig = "", ""
	raw, _ := json.Marshal(a) // plain strings and ints cannot fail to marshal
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// Line returns the anchor as one JSON line without the newline.
func (a Anchor) Line() []byte {
	raw, _ := json.Marshal(a)
	return raw
}

// Parse decodes one anchor line and checks that its hash is the one it states.
func Parse(line []byte) (Anchor, error) {
	var a Anchor
	if err := json.Unmarshal(line, &a); err != nil {
		return Anchor{}, fmt.Errorf("anchor line: %w", err)
	}
	if a.Count < 1 || len(a.Head) != sha256.Size*2 {
		return Anchor{}, errors.New("anchor line: count or head missing")
	}
	if a.Hash != a.ComputeHash() {
		return Anchor{}, errors.New("anchor line: hash does not match the content")
	}
	return a, nil
}

// VerifySig reports whether Sig is a valid signature of Hash by the key in
// pub (hex). An unsigned anchor returns false.
func (a Anchor) VerifySig(pub string) bool {
	key, err := hex.DecodeString(pub)
	if err != nil || len(key) != ed25519.PublicKeySize || a.Sig == "" {
		return false
	}
	sig, err := hex.DecodeString(a.Sig)
	if err != nil {
		return false
	}
	h, err := hex.DecodeString(a.Hash)
	return err == nil && ed25519.Verify(key, h, sig)
}
