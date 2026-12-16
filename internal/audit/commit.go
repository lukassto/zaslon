package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding"
	"encoding/hex"
	"encoding/json"
	"errors"
)

// prevMarker is the end of the part of an entry's canonical JSON that comes
// before the previous hash. "prev" is the last field that is hashed (the hash
// field itself is left out), so the canonical form is the body, the marker,
// the 64 hex digits of the previous hash and a closing prevClose.
const prevMarker = `"prev":"`

// prevClose is what follows the previous hash in the canonical form.
const prevClose = `"}`

// blockSize is the SHA-256 block size: the unit in which a [Commitment] splits the body.
const blockSize = 64

// maxTail bounds the tail of a commitment: less than one block of body, and the marker.
const maxTail = blockSize + len(prevMarker)

// ErrCommitment means that a commitment is malformed or does not belong to the hash it is checked against.
var ErrCommitment = errors.New("audit: bad commitment")

// ParseLine decodes one stored line (without its newline) and checks that it
// is exactly what Append writes: canonical, of a known version and with the
// hash it states. It does not check the link to the previous line. Code that
// reads a log or an excerpt of one outside this package uses it, so there is
// one definition of a valid line.
func ParseLine(line []byte) (Entry, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return Entry{}, err
	}
	return parseLine(line, cfg.Genesis.Length)
}

// Line returns the stored form of e without the newline: its canonical JSON,
// hash included. For an entry that [ParseLine] accepted it is the stored line.
func Line(e Entry) ([]byte, error) {
	line, err := json.Marshal(e)
	return line, wrap("encode", err)
}

// A Commitment lets someone check the hash of an entry, and so its place in a
// chain, without reading the entry. It is the state of SHA-256 after the
// whole blocks of the entry's canonical JSON up to the previous hash, and the
// few bytes after them. The tail is less than one block of the entry's own
// text before the previous hash, so a commitment does reveal the end of that
// body: the trailing fields of the entry, such as the version of Zaslon and
// the end of a long preview. It never holds the start, where the time, the
// tool, the verdict and the rule are, and the state cannot be turned back
// into the blocks it summarises.
type Commitment struct {
	// State is the binary form of the SHA-256 state, see [encoding.BinaryMarshaler].
	State []byte
	// Tail is what follows the whole blocks, up to and including the "prev" marker.
	Tail []byte
}

// Commit makes the commitment of a stored line. It refuses a line that does
// not parse, and checks that the commitment reproduces the hash of the line.
func Commit(line []byte) (Commitment, Entry, error) {
	e, err := ParseLine(line)
	if err != nil {
		return Commitment{}, Entry{}, err
	}
	at := bytes.LastIndex(line, []byte(prevMarker))
	if at < 0 {
		return Commitment{}, Entry{}, ErrCommitment
	}
	body := line[:at+len(prevMarker)]
	// The marker stays whole in the tail, so a reader can check where it ends.
	whole := (len(body) - len(prevMarker)) / blockSize * blockSize
	h := sha256.New()
	_, _ = h.Write(body[:whole])
	state, err := h.(encoding.BinaryMarshaler).MarshalBinary()
	if err != nil {
		return Commitment{}, Entry{}, ErrCommitment
	}
	c := Commitment{State: state, Tail: bytes.Clone(body[whole:])}
	if got, err := c.Hash(e.Prev); err != nil || got != e.Hash {
		return Commitment{}, Entry{}, ErrCommitment
	}
	return c, e, nil
}

// Hash returns the hash that the entry has when it follows prev: the hash a
// log stores for it. It errors when the commitment is malformed.
func (c Commitment) Hash(prev string) (string, error) {
	if !isHex(prev, sha256.Size*2) || !bytes.HasSuffix(c.Tail, []byte(prevMarker)) || len(c.Tail) > maxTail {
		return "", ErrCommitment
	}
	h := sha256.New()
	if err := h.(encoding.BinaryUnmarshaler).UnmarshalBinary(c.State); err != nil {
		return "", ErrCommitment
	}
	_, _ = h.Write(c.Tail)
	_, _ = h.Write([]byte(prev))
	_, _ = h.Write([]byte(prevClose))
	return hex.EncodeToString(h.Sum(nil)), nil
}
