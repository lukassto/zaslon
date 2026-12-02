package canary

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// refHash is the short digest that stands in for the anchors in logs. It is
// derived from anchors with at least 64 bits of entropy each, so it cannot be
// searched back to a value, and the loader recomputes it to detect tampering.
func refHash(anchors []string, length int) string {
	sum := sha256.Sum256([]byte(strings.Join(anchors, "\n")))
	return hex.EncodeToString(sum[:])[:length]
}

// Ref returns the reference to put in logs and audit entries, such as canary:ab12cd34.
func (c Canary) Ref(cfg HashConfig) string { return cfg.Prefix + c.Hash }

// newID draws a canary id such as cn_ab3x7q2k9d.
func (g *Generator) newID() (string, error) {
	tail, err := g.rand.pick(g.cfg.ID.Alphabet, g.cfg.ID.Length)
	if err != nil {
		return "", err
	}
	return g.cfg.ID.Prefix + tail, nil
}

// validID reports whether id has the shape newID produces. Ids become file
// names, so anything else is refused before it reaches the file system.
func (c Config) validID(id string) bool {
	p := c.ID.Prefix
	if len(id) != len(p)+c.ID.Length || !strings.HasPrefix(id, p) {
		return false
	}
	return !strings.ContainsFunc(id[len(p):], func(r rune) bool {
		return !strings.ContainsRune(c.ID.Alphabet, r)
	})
}

func isHex(s string) bool {
	if s == "" {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil && len(s)%2 == 0
}
