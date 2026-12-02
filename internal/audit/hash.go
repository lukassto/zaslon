package audit

import (
	"crypto/sha256"
	"encoding/hex"
)

// HashInput returns the hex SHA-256 to put in [Entry.InputSHA256].
func HashInput(input []byte) string {
	sum := sha256.Sum256(input)
	return hex.EncodeToString(sum[:])
}

// hashSession returns the first n bytes of the SHA-256 of id in hex.
func hashSession(id string, n int) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:n])
}

// HashSession returns the stored form of a session id: the leading bytes of
// its SHA-256 in hex, as many as the embedded configuration says (16). Enough
// to correlate entries, useless for recovering the id.
func HashSession(id string) string {
	cfg, err := DefaultConfig()
	if err != nil {
		return ""
	}
	return hashSession(id, cfg.Limits.SessionHashBytes)
}

func isHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
