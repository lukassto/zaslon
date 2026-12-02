package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
)

// seal links e to prev and returns the line to write, newline included.
func seal(e Entry, prev string) ([]byte, Entry, error) {
	e.Prev = prev
	e.Hash = ""
	canon, err := json.Marshal(e)
	if err != nil {
		return nil, e, wrap("encode", err)
	}
	e.Hash = digest(canon)
	line, err := json.Marshal(e)
	if err != nil {
		return nil, e, wrap("encode", err)
	}
	return append(line, '\n'), e, nil
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// parseLine decodes one line (without its newline) and checks that it is
// exactly what [seal] would have produced, hash included. It does not check the
// link to the previous line. The error texts are the Report.Problem texts.
func (l *Log) parseLine(line []byte) (Entry, error) { return parseLine(line, l.cfg.Genesis.Length) }

func parseLine(line []byte, hashLen int) (Entry, error) {
	var e Entry
	if err := json.Unmarshal(line, &e); err != nil {
		return Entry{}, wrap("bad_entry", err)
	}
	if e.Version > FormatVersion {
		return Entry{}, fail("newer_version", "version", strconv.Itoa(e.Version), "known", strconv.Itoa(FormatVersion))
	}
	if e.Version != FormatVersion {
		return Entry{}, fail("bad_version", "version", strconv.Itoa(e.Version))
	}
	if !isHex(e.Prev, hashLen) {
		return Entry{}, fail("bad_prev")
	}
	again, err := json.Marshal(e)
	if err != nil || !bytes.Equal(again, line) {
		return Entry{}, fail("not_canonical")
	}
	claimed := e.Hash
	e.Hash = ""
	canon, err := json.Marshal(e)
	if err != nil || digest(canon) != claimed {
		return Entry{}, fail("bad_hash")
	}
	e.Hash = claimed
	return e, nil
}
