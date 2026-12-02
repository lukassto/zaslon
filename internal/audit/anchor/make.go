package anchor

import (
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"time"
)

// Signer signs the hash of an anchor. The private key stays inside it.
type Signer interface {
	// Public is the ed25519 public key.
	Public() ed25519.PublicKey
	Sign(msg []byte) ([]byte, error)
}

// Head is what an anchor records about a log: the number of entries and the
// hash of the last one, as reported by a verification of the log.
type Head struct {
	Count int
	Hash  string
}

// Make builds the anchor for head. prev is the hash of the previous anchor
// (the genesis value for the first), signer may be nil for an unsigned anchor.
func Make(cfg Config, head Head, prev string, now time.Time, signer Signer) (Anchor, error) {
	if head.Count < 1 || head.Hash == "" {
		return Anchor{}, errors.New("the audit log has no entries to anchor")
	}
	a := Anchor{Version: cfg.Version, Time: now.UTC().Format(cfg.TimeLayout), Count: head.Count, Head: head.Hash, Prev: prev}
	if signer != nil {
		a.Pub = hex.EncodeToString(signer.Public())
	}
	a.Hash = a.ComputeHash()
	if signer == nil {
		return a, nil
	}
	h, _ := hex.DecodeString(a.Hash)
	sig, err := signer.Sign(h)
	if err != nil {
		return Anchor{}, err
	}
	a.Sig = hex.EncodeToString(sig)
	return a, nil
}
