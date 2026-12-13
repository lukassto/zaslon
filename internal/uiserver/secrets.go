package uiserver

import (
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"io"
)

// randomToken returns n random bytes as hex. The source is injected so that
// tests are deterministic and a failing source fails the call.
func randomToken(r io.Reader, n int) (string, error) {
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", fmt.Errorf("uiserver: random: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// equal compares two secrets in constant time.
func equal(a, b string) bool {
	return len(a) == len(b) && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
