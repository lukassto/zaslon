package update

import (
	"bytes"
	"encoding/hex"
	"strings"
)

// sha256Hex is the length of a hex encoded SHA-256 digest.
const sha256Hex = 64

// Checksums maps file names to lower case hex SHA-256 digests.
type Checksums map[string]string

// ParseChecksums reads the sha256sum text format that goreleaser writes:
// "<64 hex>  <name>", with "*" instead of the second space in binary mode.
// It is strict because it parses a file that decides what gets installed: any
// malformed line, a path in a name or two different digests for one name is an
// error, and an empty file is an error.
func ParseChecksums(data []byte) (Checksums, error) {
	out := Checksums{}
	for _, raw := range bytes.Split(data, []byte("\n")) {
		line := strings.TrimSuffix(string(raw), "\r")
		if line == "" {
			continue
		}
		sum, name, problem := parseChecksumLine(line)
		if problem != "" {
			return nil, newErr(ErrBadChecksums, "error.bad_checksums", "detail", problem)
		}
		if old, dup := out[name]; dup && old != sum {
			return nil, newErr(ErrBadChecksums, "error.bad_checksums", "detail", "conflicting digests for "+name)
		}
		out[name] = sum
	}
	if len(out) == 0 {
		return nil, newErr(ErrBadChecksums, "error.bad_checksums", "detail", "no entries")
	}
	return out, nil
}

// parseChecksumLine returns a problem description, empty when the line is fine.
func parseChecksumLine(line string) (sum, name, problem string) {
	if len(line) < sha256Hex+3 || line[sha256Hex] != ' ' || (line[sha256Hex+1] != ' ' && line[sha256Hex+1] != '*') {
		return "", "", "line is not '<sha256>  <name>'"
	}
	sum = strings.ToLower(line[:sha256Hex])
	if _, err := hex.DecodeString(sum); err != nil {
		return "", "", "digest is not hex"
	}
	name = line[sha256Hex+2:]
	if !safeAssetName(name) {
		return "", "", "file name is not a plain name"
	}
	return sum, name, ""
}

// safeAssetName rejects anything that is not a bare file name.
func safeAssetName(n string) bool {
	if n == "" || n == "." || n == ".." || strings.ContainsAny(n, "/\\\x00:") {
		return false
	}
	for _, r := range n {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// Lookup returns the digest of name.
func (c Checksums) Lookup(name string) (string, bool) {
	s, ok := c[name]
	return s, ok
}
